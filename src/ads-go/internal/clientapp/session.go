/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// A session with an AMS router: the connection, and what its failures mean.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/otfabric/go-ads/adscodec"
	"github.com/otfabric/go-ads/ams"
	"github.com/otfabric/go-ads/client"
	"github.com/otfabric/go-ads/discovery"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

// maxHandles is the most variables open in one session (the library allows
// 4096 unless told).
const maxHandles = 200000

// maxSubscriptions is the most of one session, over all its runtimes.
const maxSubscriptions = 20000

type session struct {
	c  *Connection
	e  Endpoint
	cl *client.Client

	netID ams.NetID // of the PLC
	local ams.Addr  // ours
	localIP,
	discovered string

	single bool // one request for each variable

	up       atomic.Bool // a runtime has been polled
	answered atomic.Bool // the router has answered a request
}

// discoveryPort is the UDP port asked for the NetID; tests change it.
var discoveryPort = discovery.DefaultPort

// dial connects. It does not show that the router accepts us: ADS has no
// handshake, the first request does.
func (s *session) dial(ctx context.Context) error {
	cfg := s.c.Cfg
	s.netID = cfg.NetID
	if s.netID == (ams.NetID{}) {
		d, err := discovery.Identify(ctx, net.JoinHostPort(s.e.Host, discoveryPort), discovery.WithTimeout(cfg.Timeout))
		if err != nil {
			return fmt.Errorf("the NetID of the PLC was not found (set amsNetId): %w", err)
		}
		s.netID, s.discovered = d.Addr.NetID, d.Name
	}

	dialer := &net.Dialer{Timeout: cfg.Timeout, KeepAlive: 15 * time.Second}
	if cfg.LocalBind != "" {
		host := cfg.LocalBind
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h // the port of a client connection is the system's choice
		}
		a, err := net.ResolveTCPAddr("tcp", net.JoinHostPort(host, "0"))
		if err != nil {
			return fmt.Errorf("ipAddressLocalBind: %w", err)
		}
		dialer.LocalAddr = a
	}

	// The local address: what the library would take, with our port, or the
	// configured NetID.
	local := ams.Addr{NetID: cfg.LocalNetID, Port: cfg.LocalAmsPort}
	s.localIP = localIPv4(cfg.LocalBind, s.e)
	if local.NetID == (ams.NetID{}) {
		ip := net.ParseIP(s.localIP).To4()
		if ip == nil {
			return errors.New("no local IPv4 address to make our NetID of: set localAmsNetId")
		}
		local.NetID = ams.NetID{ip[0], ip[1], ip[2], ip[3], 1, 1}
	}
	s.local = local
	s.c.stat(func(st *Stats) { st.NetID, st.LocalNetID = s.netID.String(), local.NetID.String() })

	opts := []client.Option{
		client.WithLocalAddr(local),
		client.WithRequestTimeout(cfg.Timeout),
		client.WithLimits(client.Limits{Handles: maxHandles, Subscriptions: maxSubscriptions}),
		client.WithDialer(dialer.DialContext),
	}
	s.single = !cfg.SumCommands || s.c.sumsOf(s.e).none
	s.c.stat(func(st *Stats) { st.Single = s.single })
	if s.single {
		opts = append(opts, client.WithSingleRequests())
	}
	if cfg.Secure != nil {
		opts = append(opts, client.WithTLS(*cfg.Secure))
	}
	if jslog.Level() >= jslog.LevelDebug {
		h := slog.New(jslog.NewTextSlogger().Handler()).With("connection", cfg.Name)
		opts = append(opts, client.WithLogger(h))
	}
	dctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	cl, err := client.Dial(dctx, s.e.String(), opts...)
	if err != nil {
		return err
	}
	s.cl = cl
	s.c.stat(func(st *Stats) { st.Sessions++ })
	return nil
}

// close tells the router that we end.
func (s *session) close() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.cl.Shutdown(ctx)
}

func (s *session) device(port uint16) *client.Device {
	return s.cl.Device(ams.Addr{NetID: s.netID, Port: port})
}

// localIPv4 is the local address towards an endpoint: no packet is sent.
func localIPv4(bind string, e Endpoint) string {
	if h, _, err := net.SplitHostPort(bind); err == nil {
		bind = h
	}
	if bind != "" {
		return bind
	}
	conn, err := net.Dial("udp4", net.JoinHostPort(e.Host, strconv.Itoa(e.Port)))
	if err != nil {
		return ""
	}
	defer conn.Close()
	h, _, _ := net.SplitHostPort(conn.LocalAddr().String())
	return h
}

// returnCode is the ADS or AMS code of an error, 0 without one.
func returnCode(err error) adscodec.ReturnCode {
	var code adscodec.ReturnCode
	if errors.As(err, &code) {
		return code
	}
	return 0
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.Is(err, client.ErrTimeout) || errors.Is(err, os.ErrDeadlineExceeded) ||
		errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout()
}

// errText is the end of a session as shown in statistics and the log.
func (s *session) errText(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused: is TwinCAT running, and is port " + strconv.Itoa(s.e.Port) + " open in the firewall?"
	case returnCode(err) == adscodec.CodeTargetMachineNotFound:
		return fmt.Sprintf("NetID %s is not known by the router: check amsNetId", s.netID)
	case s.cl != nil && !s.answered.Load() && (errors.Is(err, client.ErrConnectionLost) || isTimeout(err)):
		return fmt.Sprintf("no answer from the AMS router: add a route on the PLC for NetID %s and address %s (%v)",
			s.local.NetID, s.localIP, err)
	}
	return err.Error()
}

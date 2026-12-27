/*
 * IEC 61850 MMS Client driver for {json:scada}, in Go.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

// Per-IED connection state machine: the port of Process(Iec61850Connection)
// from the C# driver.

package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"github.com/dscsystems/go-iec61850/client"
	"github.com/dscsystems/go-iec61850/mms"
	"github.com/dscsystems/go-iec61850/model"
)

// connectionLoop keeps one association to an IED alive, reconnecting for as
// long as the driver runs.
func connectionLoop(ctx context.Context, conn *Iec61850Connection) {
	for {
		if ctx.Err() != nil {
			return
		}
		if !redundancy.Active() {
			time.Sleep(1 * time.Second)
			continue
		}

		err := runConnection(ctx, conn)
		jslog.Log(jslog.LevelBasic, "%sException", conn.Name)
		if err != nil {
			jslog.Log(jslog.LevelBasic, "%v", err)
		}
		closeConnection(conn)
		// what was held from this association is old when the next one begins
		dropHeld(conn.ProtocolConnectionNumber)

		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

// requestTimeout is the per-request budget, from the connection's timeoutMs.
func (c *Iec61850Connection) requestTimeout() time.Duration {
	if c.TimeoutMs <= 0 {
		return 20 * time.Second
	}
	return time.Duration(c.TimeoutMs) * time.Millisecond
}

// splitHostPort resolves the endpoint of a connection. Only the first entry
// of ipAddresses is used, as in the C# driver; the default port is 102.
func splitHostPort(addr string) string {
	addr = strings.TrimSpace(addr)
	if host, port, err := net.SplitHostPort(addr); err == nil {
		if _, err := strconv.Atoi(port); err == nil {
			return net.JoinHostPort(host, port)
		}
	}
	return net.JoinHostPort(strings.Trim(addr, "[]"), "102")
}

// runConnection establishes the association, discovers the model, activates
// reports and then polls the entries that no report covers. It returns when
// the association drops or this node goes inactive.
func runConnection(ctx context.Context, conn *Iec61850Connection) error {
	opts := []client.Option{client.WithTimeout(conn.requestTimeout())}
	if conn.UseSecurity {
		jslog.Log(jslog.LevelBasic, "%s Using TLS", conn.Name)
		tlsCfg, err := buildTLS(conn)
		if err != nil {
			return fmt.Errorf("%s TLS configuration error: %w", conn.Name, err)
		}
		opts = append(opts, client.WithTLS(conn.withCertEvents(tlsCfg)))
	}
	if conn.Password != "" {
		opts = append(opts, client.WithPassword(conn.Password))
	}
	if lg := libLogger(); lg != nil {
		opts = append(opts, client.WithLogger(lg))
	}

	addr := splitHostPort(conn.IPAddresses[0])
	jslog.Log(jslog.LevelBasic, "%s Connecting to %s", conn.Name, addr)
	conn.secNewAssociation(addr)

	dialCtx, cancelDial := context.WithTimeout(ctx, conn.requestTimeout())
	cli, err := client.Dial(dialCtx, addr, opts...)
	cancelDial()
	if err != nil {
		if conn.UseSecurity {
			conn.secDialFailed(err)
		}
		return fmt.Errorf("%s Connection error: %w", conn.Name, err)
	}
	conn.SetClient(cli)
	conn.localIP = routeLocalIP(addr)

	// MMS Identify is part of the peer identification: with it off the
	// driver sends no identification request at all.
	if conn.PeerIdentification {
		idCtx, cancelID := context.WithTimeout(ctx, conn.requestTimeout())
		vendor, modelName, revision, err := cli.MMS().Identify(idCtx)
		cancelID()
		if err == nil {
			jslog.Log(jslog.LevelBasic, "Vendor:   %s", vendor)
			jslog.Log(jslog.LevelBasic, "Model:    %s", modelName)
			jslog.Log(jslog.LevelBasic, "Revision: %s", revision)
		} else {
			jslog.Log(jslog.LevelDetailed, "%s Identify not supported: %v", conn.Name, err)
		}
		identifyPeer(ctx, conn, cli, vendor, modelName, revision, err)
	}

	conn.Datasets = nil
	conn.Brcb = nil
	conn.Urcb = nil
	conn.TakeSubscriptions()
	// Report coverage belongs to an association: the blocks enabled on this
	// one mark their members again.
	conn.ResetEntryReports()
	conn.mu.Lock()
	conn.RcbByRptID = map[string]*rcbState{}
	conn.RcbByDataSet = map[string]*rcbState{}
	conn.retryRCBs = nil
	conn.mu.Unlock()

	removeDiag := installReportDiagnostics(conn)
	defer removeDiag()

	if err := discoverServer(ctx, conn); err != nil {
		return err
	}

	return pollLoop(ctx, conn)
}

// pollLoop reads the entries not covered by a report, then waits giInterval
// seconds while watching for the association dropping or this node going
// inactive — the port of the C# read/wait loop.
func pollLoop(ctx context.Context, conn *Iec61850Connection) error {
	cli := conn.Client()
	nextRetry := time.Now().Add(rcbRetryInterval)
	for {
		if err := pollSweep(ctx, conn); err != nil {
			return err
		}
		// Report blocks another client held at discovery are tried again,
		// e.g. those a redundant node that died still has reserved.
		if !time.Now().Before(nextRetry) {
			retryRCBs(ctx, conn)
			nextRetry = time.Now().Add(rcbRetryInterval)
		}

		wait := time.Duration(conn.GiInterval * float64(time.Second))
		if wait <= 0 {
			wait = time.Second
		}
		deadline := time.After(wait)
		tick := time.NewTicker(100 * time.Millisecond)
		for waiting := true; waiting; {
			select {
			case <-ctx.Done():
				tick.Stop()
				return ctx.Err()
			case <-cli.Done():
				tick.Stop()
				return fmt.Errorf("%s Connection error detected! %v", conn.Name, cli.Err())
			case <-deadline:
				waiting = false
			case <-tick.C:
				if !redundancy.Active() {
					tick.Stop()
					return fmt.Errorf("%s Node inactive! Disconnecting ...", conn.Name)
				}
				if cli.State() != mms.StateConnected {
					tick.Stop()
					return fmt.Errorf("%s Connection error detected!", conn.Name)
				}
				if err := readAsked(ctx, conn); err != nil {
					tick.Stop()
					return err
				}
			}
		}
		tick.Stop()
	}
}

// pollSweep issues one read per entry that no report covers. The reads are
// issued together and collected afterwards: the library holds the number
// actually outstanding to what the association negotiated, which is the
// back-pressure the C# driver was getting from its retry-on-error-6 loop.
func pollSweep(ctx context.Context, conn *Iec61850Connection) error {
	conn.mu.Lock()
	order := slices.Clone(conn.EntryOrder)
	conn.mu.Unlock()
	return readEntries(ctx, conn, order, false)
}

// readEntries is pollSweep for the entries of the given keys, the reported
// ones too when reported is set.
func readEntries(ctx context.Context, conn *Iec61850Connection, order []string, reported bool) error {
	cli := conn.Client()
	now := time.Now()

	// The reads run concurrently up to the association's outstanding limit,
	// so the sweep needs the per-request budget once per batch, not once
	// for the whole sweep.
	outstanding := cli.MMS().MaxServOutstanding()
	if outstanding < 1 {
		outstanding = 1
	}
	batches := (len(order) + outstanding - 1) / outstanding
	if batches < 1 {
		batches = 1
	}
	readCtx, cancel := context.WithTimeout(ctx, conn.requestTimeout()*time.Duration(batches))
	defer cancel()

	type pending struct {
		entry *Iec61850Entry
		req   *client.ReadRequest
	}
	var reqs []pending

	for i, key := range order {
		entry := conn.Entry(key)
		if entry == nil || (!reported && conn.EntryHasReport(entry)) { // in a report: not polled
			continue
		}
		if len(entry.Parts) == 0 && scanGate.Off(now, scanPoint{conn.ProtocolConnectionNumber, entry.Path}) {
			continue
		}
		if entry.FC == model.CO {
			// A control object is an output: reading it returns the operate
			// structure, not a measurement. Its state is the supervised
			// twin, which is polled or reported on its own.
			continue
		}
		tag := entry.JsTag
		if tag == "" {
			tag = entry.Path
		}
		jslog.Log(jslog.LevelBasic, "%s Async Reading %s %s ind:%d", conn.Name, entry.Path, entry.FC, i+1)
		reqs = append(reqs, pending{
			entry: entry,
			req:   cli.ReadAsync(readCtx, model.ObjectReference(entry.Path), entry.FC),
		})
	}

	// Everything is reported, so nothing above would notice an IED that
	// keeps the TCP connection open but stopped answering. Ask it
	// something: any answer, a refusal included, means it is alive.
	if len(reqs) == 0 {
		_, _, _, err := cli.MMS().Identify(readCtx)
		if isAssociationDown(ctx, cli, err) {
			return fmt.Errorf("%s Connection error detected! IED not answering: %v", conn.Name, err)
		}
		return nil
	}

	for _, p := range reqs {
		value, err := p.req.Result()
		tag := p.entry.JsTag
		if tag == "" {
			tag = p.entry.Path
		}
		if err != nil {
			if isAssociationDown(ctx, cli, err) {
				return fmt.Errorf("%s Connection error detected! %v", conn.Name, err)
			}
			jslog.Log(jslog.LevelBasic, "%s READ  %s %s\n    Read error: %v", conn.Name, p.entry.Path, tag, err)
			conn.secReadError(p.entry, err)
			continue
		}
		var log strings.Builder
		if jslog.Level() > jslog.LevelNoLog {
			fmt.Fprintf(&log, "%s READ  %s %s", conn.Name, p.entry.Path, tag)
		}
		// A point the driver discovered itself publishes its tag; a point
		// configured in realtimeData already has one.
		selfPublish := conn.AutoCreateTags && p.entry.AutoPublish
		emitValues(conn, p.entry, value, selfPublish, false, 0, &log)
		jslog.Log(jslog.LevelBasic, "%s", log.String())
	}
	return nil
}

// isAssociationDown separates a dead link from a rejected point. A
// data-access error or a service error means the point is bad; anything the
// transport reports, or a client whose state already dropped, means the
// association is gone. So does a request that ran out of time while the
// driver itself was not stopping: the IED holds the connection but no
// longer answers, and only a new association can recover from that.
func isAssociationDown(ctx context.Context, cli *client.Client, err error) bool {
	if err == nil {
		return false
	}
	if ctx.Err() != nil {
		return false // the driver is stopping: says nothing about the link
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var dae mms.DataAccessError
	if errors.As(err, &dae) {
		return false
	}
	var se *mms.ServiceError
	if errors.As(err, &se) {
		return false
	}
	return cli.State() != mms.StateConnected
}

// disableTimeout bounds the disable of one report block on close.
const disableTimeout = 5 * time.Second

// closeConnection releases report subscriptions and the association. Each
// block gets a budget of its own: a shared one let a slow IED leave the later
// blocks enabled, and some IEDs keep an enabled block owned by the dead
// association until they restart.
func closeConnection(conn *Iec61850Connection) {
	cli := conn.Client()
	if cli == nil {
		return
	}
	budget := conn.requestTimeout()
	if budget > disableTimeout {
		budget = disableTimeout
	}
	for _, sub := range conn.TakeSubscriptions() {
		if cli.State() != mms.StateConnected {
			break // nothing can be written any more
		}
		ctx, cancel := context.WithTimeout(context.Background(), budget)
		if err := sub.Disable(ctx); err != nil {
			jslog.Log(jslog.LevelBasic, "%s Report block disable failed: %v", conn.Name, err)
		}
		cancel()
	}
	_ = cli.Close()
	conn.SetClient(nil)
}

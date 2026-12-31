/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package loopback

import (
	"crypto/tls"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"modbus-go/internal/clientapp"
	"modbus-go/internal/mbnet"
	"modbus-go/internal/serverapp"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const pinningRefused = "allowOnlySpecificCertificates is set but peerCertFilePath is empty"

func pinningServer(t *testing.T, c certs, set bson.M) (*serverapp.Server, cmdSink) {
	t.Helper()
	doc := bson.M{"protocolConnectionNumber": srvConn, "name": "SRV", "connectionMode": serverapp.ModeTLS,
		"ipAddressLocalBind": "127.0.0.1:0", "localCertFilePath": c.srvCert, "privateKeyFilePath": c.srvKey}
	for k, v := range set {
		doc[k] = v
	}
	cmds := cmdSink{ch: make(chan bson.D, 4)}
	srv := serverapp.NewServer(serverapp.Normalize(doc), cmds, nil)
	srv.PM.Rebuild(serverTags())
	srv.Start()
	t.Cleanup(srv.Stop)
	return srv, cmds
}

// A pinning without certificates is a configuration error whatever
// chainValidation says; without the pinning an empty peerCertFilePath is valid.
func TestTLSConfigPinningWithoutCertificates(t *testing.T) {
	c := makeCerts(t)
	for _, chain := range []bool{true, false} {
		for _, pin := range []bool{true, false} {
			for _, peer := range []string{"", c.srvCert} {
				t.Run(fmt.Sprintf("chain=%v/pin=%v/peer=%v", chain, pin, peer != ""), func(t *testing.T) {
					o := mbnet.TLSOptions{LocalCertFilePath: c.srvCert, PrivateKeyFilePath: c.srvKey, PeerCertFilePath: peer,
						ChainValidation: chain, AllowOnlySpecificCertificates: pin, AllowTLSv12: true, AllowTLSv13: true}
					refuse := pin && peer == ""
					check := func(side string, cfg *tls.Config, err error) {
						t.Helper()
						if refuse {
							if cfg != nil || err == nil || !strings.Contains(err.Error(), pinningRefused) {
								t.Errorf("%s: config=%v err=%v, want the pinning refused", side, cfg != nil, err)
							}
							return
						}
						if err != nil {
							t.Errorf("%s: %v", side, err)
						} else if got := cfg.VerifyPeerCertificate != nil; got != pin {
							t.Errorf("%s: pinning callback set=%v, want %v", side, got, pin)
						}
					}
					cfg, err := mbnet.ClientTLSConfig(o, "127.0.0.1")
					check("client", cfg, err)
					cfg, err = mbnet.ServerTLSConfig(o)
					check("server", cfg, err)
				})
			}
		}
	}
}

func TestServerPinningWithoutCertificatesDoesNotListen(t *testing.T) {
	srv, _ := pinningServer(t, makeCerts(t), bson.M{"allowOnlySpecificCertificates": true, "chainValidation": false})
	waitFor(t, "the listener to answer", 5*time.Second, func() bool {
		return srv.Addr() != "" || srv.Stats().Status == "listen failed"
	})
	if a, st := srv.Addr(), srv.Stats(); a != "" || !strings.Contains(st.LastError, pinningRefused) {
		t.Fatalf("addr=%q lastError=%q, want the configuration refused", a, st.LastError)
	}
}

// A master writes to the command point hr:10 with the pinned certificate,
// with another one and without any.
func TestServerPinning(t *testing.T) {
	for _, chain := range []bool{false, true} {
		t.Run(fmt.Sprintf("chain=%v", chain), func(t *testing.T) { testServerPinning(t, chain) })
	}
}

func testServerPinning(t *testing.T, chain bool) {
	c, other := makeCerts(t), makeCerts(t)
	srv, cmds := pinningServer(t, c, bson.M{
		"allowOnlySpecificCertificates": true, "chainValidation": chain, "peerCertFilePath": c.cliCert})
	waitFor(t, "server listening", 5*time.Second, func() bool { return srv.Addr() != "" })
	for _, tc := range []struct {
		name, cert, key string
		accepted        bool
	}{
		{"none", "", "", false},
		{"other", other.cliCert, other.cliKey, false},
		{"pinned", c.cliCert, c.cliKey, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &tls.Config{InsecureSkipVerify: true}
			if tc.cert != "" {
				kp, err := tls.LoadX509KeyPair(tc.cert, tc.key)
				if err != nil {
					t.Fatal(err)
				}
				cfg.Certificates = []tls.Certificate{kp}
			}
			conn, err := tls.Dial("tcp", srv.Addr(), cfg)
			if err == nil {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				_, _ = conn.Write([]byte{0, 1, 0, 0, 0, 6, 1, 6, 0, 10, 0, 42})
				_, err = io.ReadFull(conn, make([]byte, 12))
			}
			want := 0
			if tc.accepted {
				want = 1
			}
			if (err == nil) != tc.accepted || len(cmds.ch) != want {
				t.Errorf("err=%v, commands relayed=%d, want accepted=%v", err, len(cmds.ch), tc.accepted)
			}
		})
	}
}

// The driver connects only to the server whose certificate it pins.
func TestClientPinning(t *testing.T) {
	own, other := makeCerts(t), makeCerts(t)
	srv, _ := pinningServer(t, own, bson.M{"chainValidation": false})
	waitFor(t, "server listening", 5*time.Second, func() bool { return srv.Addr() != "" })
	for _, tc := range []struct{ name, peer, wantErr string }{
		{"empty", "", pinningRefused},
		{"other", other.srvCert, "not one of the allowed certificates"},
		{"pinned", own.srvCert, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cli := clientapp.NewConnection(clientapp.Normalize(bson.M{
				"protocolConnectionNumber": 60.0, "name": "CLI", "connectionMode": clientapp.ModeTLS,
				"ipAddresses": bson.A{srv.Addr()}, "pollingInterval": 200.0,
				"allowOnlySpecificCertificates": true, "chainValidation": false, "peerCertFilePath": tc.peer}), &rtSink{})
			cli.Commands = ackStore{ch: make(chan string, 4)}
			cli.SetBindings([]bson.M{{"_id": "a", "tag": "AN1", "protocolSourceObjectAddress": "hr:0",
				"protocolSourceASDU": "float32", "protocolSourceCommonAddress": 1.0}})
			cli.Start()
			defer cli.Stop()
			waitFor(t, "a connection or an error", 5*time.Second, func() bool {
				return cli.Connected() || cli.Stats().LastError != ""
			})
			got := cli.Stats().LastError
			if cli.Connected() != (tc.wantErr == "") || !strings.Contains(got, tc.wantErr) {
				t.Errorf("connected=%v lastError=%q, want error %q", cli.Connected(), got, tc.wantErr)
			}
		})
	}
}

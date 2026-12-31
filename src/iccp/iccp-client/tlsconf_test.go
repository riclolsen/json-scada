package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jssecevents"
	"github.com/riclolsen/tase2/tase2"
)

// testCert is a certificate and key in PEM files, issued by a CA of its own.
type testCert struct{ ca, cert, key string }

func makeTestCert(t *testing.T, cn string) testCert {
	t.Helper()
	dir := t.TempDir()
	write := func(name, typ string, der []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	must := func(b []byte, err error) []byte {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "CA of " + cn},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	caDER := must(x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey))
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: cn},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der := must(x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, caKey))
	return testCert{ca: write("ca.pem", "CERTIFICATE", caDER), cert: write("cert.pem", "CERTIFICATE", der),
		key: write("key.pem", "PRIVATE KEY", must(x509.MarshalPKCS8PrivateKey(key)))}
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func TestPinningWithoutCertificatesIsRefused(t *testing.T) {
	c := makeTestCert(t, "own")
	for _, chain := range []bool{true, false} {
		for _, paths := range [][]string{nil, {""}} {
			conn := protocolConnection{UseSecurity: true, LocalCertFilePath: c.cert, PrivateKeyFilePath: c.key,
				RootCertFilePath: c.ca, ChainValidation: chain, AllowOnlySpecificCertificates: true, PeerCertFilesPaths: paths}
			err := setupTLS(tase2.NewEndpoint(tase2.EndpointActive), conn)
			if err == nil || !strings.Contains(err.Error(), "lists no certificate") {
				t.Errorf("chain=%v paths=%q: err = %v, want the pinning refused", chain, paths, err)
			}
		}
	}
}

// The driver associates only with the server whose certificate it pins, also
// when it accepts untrusted certificates.
func TestClientPinning(t *testing.T) {
	srv, other := makeTestCert(t, "server"), makeTestCert(t, "other")
	for _, tc := range []struct {
		name, pinned, root string
		chain, auto, ok    bool
	}{
		{"pinned", srv.cert, "", false, true, true},
		{"other", other.cert, "", false, true, false},
		{"pinned, chain valid", srv.cert, srv.ca, true, false, true},
		{"pinned, chain of another CA", srv.cert, other.ca, true, false, false},
		{"other, chain valid", other.cert, srv.ca, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := captureSecEvents(t)
			port := freePort(t)
			dm := tase2.NewDataModel()
			dm.AddDomain("SUB_A")
			srvEP := tase2.NewEndpoint(tase2.EndpointPassive)
			srvEP.SetLocalAPTitle("1.1.999.1", 12)
			if err := srvEP.EnableTLS(srv.cert, srv.key, "", false); err != nil {
				t.Fatal(err)
			}
			server := tase2.NewServerWithConfig(dm, srvEP, tase2.ServerConfig{Port: port, LocalAPTitle: "1.1.999.1", LocalAEQual: 12})
			if err := srvEP.Listen(port); err != nil {
				t.Fatal(err)
			}
			defer srvEP.Disconnect()
			go func() {
				if srvEP.Accept() == nil {
					_ = server.Start()
				}
			}()

			conn := protocolConnection{Name: "PIN", UseSecurity: true, RootCertFilePath: tc.root, ChainValidation: tc.chain,
				AutoAcceptUntrusted: tc.auto, AllowOnlySpecificCertificates: true, PeerCertFilesPaths: []string{tc.pinned}}
			sec := newConnSec(conn)
			defer sec.close()
			ep := tase2.NewEndpoint(tase2.EndpointActive)
			ep.SetLocalAPTitle("1.1.999.2", 12)
			ep.SetRemoteAPTitle("1.1.999.1", 12)
			ep.SetConnectTimeout(3 * time.Second)
			if err := setupTLS(ep, conn); err != nil {
				t.Fatal(err)
			}
			sec.attach(ep)
			err := ep.Connect("127.0.0.1", port)
			defer ep.Disconnect()
			if (err == nil) != tc.ok {
				t.Fatalf("connect: %v, want accepted=%v", err, tc.ok)
			}
			if !tc.ok {
				waitSecEvent(t, w, "the refused certificate", func(e jssecevents.Event) bool { return e.Kind == "tls.cert_rejected" })
				return
			}
			// The certificate was verified: no event may say it was not.
			for {
				select {
				case e := <-w.C():
					if e.Kind == "tls.weak_params" {
						t.Errorf("event %s: %s", e.Kind, fmt.Sprint(e))
					}
					continue
				default:
				}
				return
			}
		})
	}
}

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
			err := setupTLS(tase2.NewEndpoint(tase2.EndpointPassive), conn)
			if err == nil || !strings.Contains(err.Error(), "lists no certificate") {
				t.Errorf("chain=%v paths=%q: err = %v, want the pinning refused", chain, paths, err)
			}
		}
	}
}

// The server associates only with a client that presents a pinned certificate.
func TestServerPinning(t *testing.T) {
	isActive.Store(true)
	defer isActive.Store(false)
	own, client, other := makeTestCert(t, "server"), makeTestCert(t, "client"), makeTestCert(t, "other")
	for _, srv := range []struct {
		name, root string
		chain      bool
		pinnedOK   bool
	}{
		{"no chain", "", false, true},
		{"chain valid", client.ca, true, true},
		{"chain of another CA", other.ca, true, false},
	} {
		t.Run(srv.name, func(t *testing.T) {
			conn := protocolConnection{Name: "PIN", ProtocolConnectionNumber: 9401, UseSecurity: true,
				LocalCertFilePath: own.cert, PrivateKeyFilePath: own.key, RootCertFilePath: srv.root, ChainValidation: srv.chain,
				AllowOnlySpecificCertificates: true, PeerCertFilesPaths: []string{client.cert}}
			port := freePort(t)
			model := buildModel([]rtData{{ID: 41, Tag: "MEAS", Type: "analog", Group1: "SUB_A"}}, []protocolConnection{conn}, 0)
			registry := newServerRegistry()
			ep := tase2.NewEndpoint(tase2.EndpointPassive)
			ep.SetLocalAPTitle("1.1.999.1", 12)
			if err := setupTLS(ep, conn); err != nil {
				t.Fatal(err)
			}
			if err := ep.Listen(port); err != nil {
				t.Fatal(err)
			}
			defer ep.Disconnect()
			go ep.ServeClients(serveClientCallbacks(registry, model.dataModel,
				tase2.ServerConfig{Port: port, LocalAPTitle: "1.1.999.1", LocalAEQual: 12}, conn, model.datasetDefs, nil, nil))

			for _, tc := range []struct {
				name string
				c    testCert
				ok   bool
			}{{"none", testCert{}, false}, {"other", other, false}, {"pinned", client, srv.pinnedOK}} {
				cfg := &tls.Config{InsecureSkipVerify: true}
				if tc.c.cert != "" {
					kp, err := tls.LoadX509KeyPair(tc.c.cert, tc.c.key)
					if err != nil {
						t.Fatal(err)
					}
					cfg.Certificates = []tls.Certificate{kp}
				}
				cli := tase2.NewEndpoint(tase2.EndpointActive)
				cli.SetLocalAPTitle("1.1.999.2", 12)
				cli.SetRemoteAPTitle("1.1.999.1", 12)
				cli.SetConnectTimeout(3 * time.Second)
				cli.SetTLSConfig(cfg)
				err := cli.Connect("127.0.0.1", port)
				if (err == nil) != tc.ok {
					t.Errorf("client certificate %s: %v, want accepted=%v", tc.name, err, tc.ok)
				}
				cli.Disconnect()
			}
		})
	}
}

func TestServerPinningWithChainNeedsRoot(t *testing.T) {
	c := makeTestCert(t, "own")
	err := setupTLS(tase2.NewEndpoint(tase2.EndpointPassive), protocolConnection{UseSecurity: true, LocalCertFilePath: c.cert,
		PrivateKeyFilePath: c.key, ChainValidation: true, AllowOnlySpecificCertificates: true, PeerCertFilesPaths: []string{c.cert}})
	if err == nil || !strings.Contains(err.Error(), "rootCertFilePath") {
		t.Fatalf("err = %v, want rootCertFilePath required", err)
	}
}

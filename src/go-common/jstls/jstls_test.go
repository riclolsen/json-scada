package jstls

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// authority is a CA and the certificate of a server that it signed.
type authority struct {
	ca     []byte // DER
	server *x509.Certificate
}

func newAuthority(t *testing.T, name string) authority {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "server"},
		NotBefore: ca.NotBefore, NotAfter: ca.NotAfter,
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	server, err := x509.ParseCertificate(leafDER)
	if err != nil {
		t.Fatal(err)
	}
	return authority{caDER, server}
}

func block(kind string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
}

func file(t *testing.T, parts ...[]byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(path, slices.Concat(parts...), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCertPool(t *testing.T) {
	old, next, other := newAuthority(t, "old CA"), newAuthority(t, "new CA"), newAuthority(t, "other CA")
	key := block("PRIVATE KEY", []byte("not read"))
	for name, test := range map[string]struct {
		path    string
		trusted []authority
		refused []authority
	}{
		"bundle":    {file(t, block("CERTIFICATE", old.ca), block("CERTIFICATE", next.ca)), []authority{old, next}, []authority{other}},
		"one":       {file(t, block("CERTIFICATE", old.ca)), []authority{old}, []authority{next}},
		"DER":       {file(t, old.ca), []authority{old}, []authority{next}},
		"old label": {file(t, block("X509 CERTIFICATE", old.ca)), []authority{old}, []authority{next}},
		"after key": {file(t, key, []byte("a comment\n"), block("CERTIFICATE", old.ca)), []authority{old}, []authority{next}},
	} {
		t.Run(name, func(t *testing.T) {
			pool, err := CertPool(test.path)
			if err != nil {
				t.Fatal(err)
			}
			verify := func(a authority) error {
				_, err := a.server.Verify(x509.VerifyOptions{Roots: pool, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
				return err
			}
			for _, a := range test.trusted {
				if err := verify(a); err != nil {
					t.Errorf("%s not trusted: %v", a.server.Issuer.CommonName, err)
				}
			}
			for _, a := range test.refused {
				if verify(a) == nil {
					t.Errorf("%s trusted", a.server.Issuer.CommonName)
				}
			}
		})
	}
}

func TestCertPoolRefusesBadFiles(t *testing.T) {
	good := block("CERTIFICATE", newAuthority(t, "CA").ca)
	for name, path := range map[string]string{
		"missing":             filepath.Join(t.TempDir(), "none.pem"),
		"empty":               file(t),
		"key only":            file(t, block("PRIVATE KEY", []byte("not read"))),
		"damaged after a CA":  file(t, good, block("CERTIFICATE", []byte("damaged"))),
		"damaged before a CA": file(t, block("CERTIFICATE", []byte("damaged")), good),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := CertPool(path); err == nil {
				t.Error("accepted")
			}
		})
	}
}

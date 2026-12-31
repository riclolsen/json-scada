/*
 * TLS of the client associations (secure ICCP, IEC 62351-3)
 * {json:scada} - Copyright (c) 2020-present - Ricardo L. Olsen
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

package main

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"

	"github.com/riclolsen/json-scada/src/go-common/jstls"
	"github.com/riclolsen/tase2/tase2"
)

// verifiesChain reports whether the server's certificate chain is verified.
func (c protocolConnection) verifiesChain() bool {
	return c.ChainValidation && !c.AutoAcceptUntrusted
}

// setupTLS secures ep as the connection says. Without pinning the library
// builds the configuration.
func setupTLS(ep *tase2.Endpoint, conn protocolConnection) error {
	if !conn.AllowOnlySpecificCertificates {
		if err := ep.EnableTLS(conn.LocalCertFilePath, conn.PrivateKeyFilePath, conn.RootCertFilePath, false); err != nil {
			return err
		}
		if !conn.verifiesChain() {
			ep.SetTLSInsecureSkipVerify(true)
		}
		return nil
	}

	pinned, err := loadPinned(conn)
	if err != nil {
		return err
	}
	roots, err := loadRoots(conn.RootCertFilePath)
	if err != nil {
		return err
	}
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		// The certificate is checked below, not its host name.
		InsecureSkipVerify: true,
		VerifyPeerCertificate: certError(jstls.PeerVerifier(pinned, conn.verifiesChain(), roots,
			"the server presented no certificate", "the server certificate is not one of the allowed certificates")),
	}
	if conn.LocalCertFilePath != "" || conn.PrivateKeyFilePath != "" {
		cert, err := tls.LoadX509KeyPair(conn.LocalCertFilePath, conn.PrivateKeyFilePath)
		if err != nil {
			return fmt.Errorf("load TLS key pair: %w", err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	ep.SetTLSConfig(cfg)
	return nil
}

// certError is a refused certificate as Go's own verification returns it, so
// that the library reports tls.cert_rejected with the peer's certificate.
func certError(verify func([][]byte, [][]*x509.Certificate) error) func([][]byte, [][]*x509.Certificate) error {
	return func(raw [][]byte, chains [][]*x509.Certificate) error {
		err := verify(raw, chains)
		if err == nil {
			return nil
		}
		var certs []*x509.Certificate
		for _, der := range raw {
			if c, perr := x509.ParseCertificate(der); perr == nil {
				certs = append(certs, c)
			}
		}
		return &tls.CertificateVerificationError{UnverifiedCertificates: certs, Err: err}
	}
}

// loadPinned reads the certificates of peerCertFilesPaths. A pinning with
// nothing to pin to is refused: dropping it would accept any peer.
func loadPinned(conn protocolConnection) ([]*x509.Certificate, error) {
	pinned, err := jstls.LoadPinned(conn.PeerCertFilesPaths)
	if err != nil {
		return nil, err
	}
	if len(pinned) == 0 {
		return nil, errors.New("allowOnlySpecificCertificates is set but peerCertFilesPaths lists no certificate")
	}
	return pinned, nil
}

// loadRoots reads the CA bundle of rootCertFilePath (nil when empty).
func loadRoots(path string) (*x509.CertPool, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read CA file: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(data) {
		return nil, fmt.Errorf("no certificates found in CA file %q", path)
	}
	return roots, nil
}

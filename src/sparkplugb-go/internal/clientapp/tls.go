/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"crypto/tls"
	"errors"
	"fmt"
	"os"

	"github.com/riclolsen/json-scada/src/go-common/jstls"

	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

// tlsConfig is the TLS configuration of a session with e, nil for a broker
// without TLS. The files are read again for each session, so that a renewed
// certificate is taken.
func (c Config) tlsConfig(e Endpoint) (*tls.Config, error) {
	if !e.TLS {
		return nil, nil
	}
	s := c.TLS
	tc := &tls.Config{ServerName: e.Host, InsecureSkipVerify: !s.ChainValidation}
	tc.MinVersion, tc.MaxVersion = jstls.VersionWindow(s.Allow10, s.Allow11, s.Allow12, s.Allow13)
	if s.CipherList != "" {
		if tc.CipherSuites = jstls.ParseCipherList(s.CipherList); len(tc.CipherSuites) == 0 {
			return nil, errors.New("cipherList has no known cipher suite")
		}
	}
	if s.RootCertFile != "" {
		pool, err := jstls.CertPool(s.RootCertFile)
		if err != nil {
			return nil, fmt.Errorf("rootCertFilePath: %w", err)
		}
		tc.RootCAs = pool
	}
	switch {
	case s.PfxFile != "":
		data, err := os.ReadFile(s.PfxFile)
		if err != nil {
			return nil, fmt.Errorf("pfxFilePath: %w", err)
		}
		key, cert, ca, err := pkcs12.DecodeChain(data, s.Passphrase)
		if err != nil {
			return nil, fmt.Errorf("pfxFilePath: %w", err)
		}
		own := tls.Certificate{PrivateKey: key, Certificate: [][]byte{cert.Raw}, Leaf: cert}
		for _, x := range ca {
			own.Certificate = append(own.Certificate, x.Raw)
		}
		tc.Certificates = []tls.Certificate{own}
	case s.LocalCertFile != "":
		key := s.KeyFile
		if key == "" {
			key = s.LocalCertFile
		}
		own, err := tls.LoadX509KeyPair(s.LocalCertFile, key)
		if err != nil {
			return nil, fmt.Errorf("localCertFilePath/privateKeyFilePath: %w", err)
		}
		tc.Certificates = []tls.Certificate{own}
	}
	return tc, nil
}

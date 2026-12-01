/*
 * Copyright 2026 The Trickster Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package proto

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
)

const (
	network = "tcp"
	leaf    = 0
	unset   = ""
)

// Pinned is the trust a client places in one target whose certificate no authority vouches for:
// the certificates that target presented when it was first contacted, and the name to verify
// them against. A client given one trusts those certificates and nothing else.
type Pinned struct {
	Roots *x509.CertPool
	// ServerName is the name the certificate is verified against when it does not cover the
	// address the client dials; empty leaves the address itself to be verified.
	ServerName string
}

// Pin contacts addr once and returns the certificates it presents, to be trusted in place of the
// system's certificate authorities for the rest of a run. This is how a proxy with a self-signed
// certificate is tested: its certificate is still verified on every connection, against the one
// it showed first. Pin returns nil when the system already trusts the target.
func Pin(ctx context.Context, addr string) (*Pinned, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	return pinWith(ctx, addr, &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host})
}

// pinWith is Pin with the trust the first contact is judged by, which is the system's authorities
// except where a caller names its own.
func pinWith(ctx context.Context, addr string, cfg *tls.Config) (*Pinned, error) {
	host := cfg.ServerName
	d := &tls.Dialer{Config: cfg}
	conn, err := d.DialContext(ctx, network, addr)
	if err == nil {
		return nil, conn.Close()
	}
	var unverified *tls.CertificateVerificationError
	if !errors.As(err, &unverified) || len(unverified.UnverifiedCertificates) == leaf {
		return nil, err
	}
	p := &Pinned{Roots: x509.NewCertPool(), ServerName: verifiableName(unverified.UnverifiedCertificates[leaf], host)}
	for _, cert := range unverified.UnverifiedCertificates {
		p.Roots.AddCert(cert)
	}
	return p, nil
}

// verifiableName picks the name to verify a pinned certificate against: none when it already
// covers the host being dialed, otherwise the first name or address the certificate does cover.
func verifiableName(cert *x509.Certificate, host string) string {
	switch {
	case cert.VerifyHostname(host) == nil:
		return unset
	case len(cert.DNSNames) > leaf:
		return cert.DNSNames[leaf]
	case len(cert.IPAddresses) > leaf:
		return cert.IPAddresses[leaf].String()
	default:
		return unset
	}
}

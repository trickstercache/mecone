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
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	pinTimeout = 5 * time.Second
	// httptest's certificate names this host and the loopback addresses, but not "localhost"
	certName      = "example.com"
	uncoveredHost = "localhost"
	addressOnly   = "192.0.2.7"
)

func tlsServer(t *testing.T) (ts *httptest.Server, addr string) {
	t.Helper()
	ts = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(ts.Close)
	return ts, ts.Listener.Addr().String()
}

func mustGet(t *testing.T, o ClientOptions, url string) error {
	t.Helper()
	hc, err := NewClient(H1, o)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func TestPin(t *testing.T) {
	ts, addr := tlsServer(t)
	// nothing vouches for the test server's certificate, so an unpinned client refuses it
	if err := mustGet(t, ClientOptions{Timeout: pinTimeout}, ts.URL); err == nil {
		t.Fatal("a self-signed certificate was trusted without being pinned")
	}
	pinned, err := Pin(t.Context(), addr)
	if err != nil || pinned == nil {
		t.Fatalf("Pin = %+v, %v", pinned, err)
	}
	if pinned.ServerName != unset {
		t.Errorf("the certificate covers %s, yet it is verified against %q", addr, pinned.ServerName)
	}
	if err := mustGet(t, ClientOptions{Timeout: pinTimeout, Pinned: pinned}, ts.URL); err != nil {
		t.Errorf("a pinned certificate was refused: %v", err)
	}
	// what was pinned for one server is no use against another
	other, _ := tlsServer(t)
	if err := mustGet(t, ClientOptions{Timeout: pinTimeout, Pinned: &Pinned{Roots: x509.NewCertPool()}}, other.URL); err == nil {
		t.Error("a client that pinned nothing of this server's trusted it")
	}
}

func TestPinVerifiesAgainstANameTheCertificateCovers(t *testing.T) {
	_, addr := tlsServer(t)
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	byName := net.JoinHostPort(uncoveredHost, port)
	pinned, err := Pin(t.Context(), byName)
	if err != nil || pinned == nil {
		t.Fatalf("Pin = %+v, %v", pinned, err)
	}
	if pinned.ServerName != certName {
		t.Errorf("verified against %q, want %q", pinned.ServerName, certName)
	}
	if err := mustGet(t, ClientOptions{Timeout: pinTimeout, Pinned: pinned}, "https://"+byName); err != nil {
		t.Errorf("a certificate pinned under another name was refused: %v", err)
	}
}

func TestPinAlreadyTrusted(t *testing.T) {
	ts, addr := tlsServer(t)
	roots := x509.NewCertPool()
	roots.AddCert(ts.Certificate())
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	pinned, err := pinWith(t.Context(), addr, &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: host})
	if pinned != nil || err != nil {
		t.Errorf("a target that is already trusted gave %+v, %v; there is nothing to pin", pinned, err)
	}
}

func TestPinFailures(t *testing.T) {
	plain := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(plain.Close)
	for name, addr := range map[string]string{
		"a server that does not speak TLS": strings.TrimPrefix(plain.URL, "http://"),
		"an address with no port":          "127.0.0.1",
	} {
		if pinned, err := Pin(t.Context(), addr); err == nil {
			t.Errorf("%s was pinned: %+v", name, pinned)
		}
	}
}

func TestVerifiableName(t *testing.T) {
	cases := map[string]*x509.Certificate{
		unset:       {DNSNames: []string{uncoveredHost}},
		certName:    {DNSNames: []string{certName}, IPAddresses: []net.IP{net.ParseIP(addressOnly)}},
		addressOnly: {IPAddresses: []net.IP{net.ParseIP(addressOnly)}},
	}
	for want, cert := range cases {
		if got := verifiableName(cert, uncoveredHost); got != want {
			t.Errorf("verifiableName(%v, %v) = %q, want %q", cert.DNSNames, cert.IPAddresses, got, want)
		}
	}
	// a certificate that names nothing leaves the dialed address to be verified, which then fails
	if got := verifiableName(new(x509.Certificate), uncoveredHost); got != unset {
		t.Errorf("a certificate with no names is verified against %q", got)
	}
}

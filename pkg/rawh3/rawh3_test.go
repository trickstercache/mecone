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

package rawh3

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

const (
	testTimeout = 5 * time.Second
	loopback    = "127.0.0.1"
	hello       = "hello"
	first       = 0
	second      = 1
	serial      = 1
	bigBody     = 200000
	closeCode   = 0x10c
)

// peer starts an HTTP/3 server with a certificate of its own, and returns its address and the
// trust that verifies it.
func peer(t *testing.T) (addr string, trust *tls.Config) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: loopback},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP(loopback)},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pc, err := net.ListenPacket("udp", loopback+":0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http3.Server{
		Handler: http.HandlerFunc(serve),
		// the handler is given its connection, so that one path can end it
		ConnContext: func(ctx context.Context, c *quic.Conn) context.Context { return context.WithValue(ctx, connKey{}, c) },
		TLSConfig:   http3.ConfigureTLSConfig(&tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS13}),
	}
	go func() { _ = srv.Serve(pc) }()
	t.Cleanup(func() { _ = srv.Close() })
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return pc.LocalAddr().String(), &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}
}

type connKey struct{}

func serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/echo":
		body, _ := io.ReadAll(r.Body)
		_, _ = w.Write(body)
	case "/big":
		_, _ = w.Write(make([]byte, bigBody))
	case "/trailers":
		w.Header().Set("Trailer", "X-Sum")
		_, _ = io.WriteString(w, hello)
		w.Header().Set("X-Sum", "abc")
	case "/hangup":
		if conn, ok := r.Context().Value(connKey{}).(*quic.Conn); ok {
			_ = conn.CloseWithError(quic.ApplicationErrorCode(closeCode), "refused")
		}
	default:
		_, _ = io.WriteString(w, hello)
	}
}

func request(authority, method, path string, extra ...string) Part {
	return Part{Fields: append([]string{":method: " + method, ":scheme: https", ":path: " + path, ":authority: " + authority}, extra...)}
}

func converse(t *testing.T, build func(authority string) []Request) Result {
	t.Helper()
	addr, trust := peer(t)
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	res, err := Do(ctx, addr, trust, build(addr))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestRequestsAndReplies(t *testing.T) {
	res := converse(t, func(a string) []Request {
		return []Request{
			{Parts: []Part{request(a, http.MethodGet, "/")}},
			{Parts: []Part{request(a, http.MethodPost, "/echo"), {Data: []byte("hel")}, {Data: []byte("lo")}}},
		}
	})
	for i, rep := range res.Replies {
		if rep.Status != http.StatusOK || string(rep.Body) != hello || rep.Reset != nil {
			t.Errorf("reply %d = %+v", i, rep)
		}
	}
	if res.Closed || res.ConnError != nil {
		t.Errorf("connection = %+v", res)
	}
}

func TestLargeBodyAndTrailers(t *testing.T) {
	res := converse(t, func(a string) []Request {
		return []Request{
			{Parts: []Part{request(a, http.MethodGet, "/big")}},
			{Parts: []Part{request(a, http.MethodGet, "/trailers")}},
		}
	})
	if len(res.Replies[first].Body) != bigBody {
		t.Errorf("large body: %d bytes", len(res.Replies[first].Body))
	}
	if rep := res.Replies[second]; rep.Trailer.Get("x-sum") != "abc" || string(rep.Body) != hello {
		t.Errorf("reply with trailers = %+v", rep)
	}
}

func TestMalformedRequestIsRefused(t *testing.T) {
	res := converse(t, func(a string) []Request {
		return []Request{{Parts: []Part{request(a, http.MethodGet, "/", "Upper-Case: 1")}}}
	})
	if rep := res.Replies[first]; rep.Reset == nil && rep.Status < http.StatusBadRequest && !res.Closed {
		t.Errorf("a malformed request was answered: %+v, connection %+v", rep, res)
	}
}

func TestPeerEndsTheConnection(t *testing.T) {
	res := converse(t, func(a string) []Request {
		return []Request{{Parts: []Part{request(a, http.MethodGet, "/hangup")}}}
	})
	if !res.Closed || res.ConnError == nil || *res.ConnError != closeCode {
		t.Errorf("connection = %+v", res)
	}
}

func TestNoPeer(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if _, err := Do(ctx, loopback+":1", &tls.Config{MinVersion: tls.VersionTLS13}, nil); err == nil {
		t.Error("dialing nothing reported no error")
	}
}

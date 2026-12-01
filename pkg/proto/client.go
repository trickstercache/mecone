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
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/quic-go/quic-go/http3"
)

const (
	maxIdleConnsPerHost = 64
	idleConnTimeout     = 90 * time.Second
)

// ClientOptions configures clients built by NewClient.
type ClientOptions struct {
	Timeout time.Duration
	// Pinned makes the client trust only the certificates a target presented earlier, for proxies
	// under test whose certificates no authority vouches for. Nil trusts the system's authorities.
	Pinned *Pinned
}

// Factory builds clients that all speak one protocol to one kind of peer. Each client it builds
// has connections of its own, so nothing one of them does to a connection can reach another.
type Factory struct {
	protocols *http.Protocols
	forceH2   bool
	// quic is set for HTTP/3, which runs over QUIC and so has a transport of its own
	quic    bool
	options ClientOptions
}

// NewFactory checks that p can be spoken and returns a factory of clients that speak only p.
func NewFactory(p Proto, o ClientOptions) (*Factory, error) {
	protos := new(http.Protocols)
	switch p {
	case H1:
		protos.SetHTTP1(true)
	case H2:
		protos.SetHTTP2(true)
	case H2C:
		protos.SetUnencryptedHTTP2(true)
	case H3:
	default:
		return nil, fmt.Errorf("unknown protocol %q", p)
	}
	return &Factory{protocols: protos, forceH2: p == H2, quic: p == H3, options: o}, nil
}

// TLSConfig is how the factory's clients verify a TLS peer: against the system's authorities, or
// against the pinned certificates alone when there are any.
func (f *Factory) TLSConfig() *tls.Config {
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if f.options.Pinned != nil {
		tlsConfig.RootCAs, tlsConfig.ServerName = f.options.Pinned.Roots, f.options.Pinned.ServerName
	}
	return tlsConfig
}

// Client returns a new client with no connections open. It never follows redirects, negotiates
// compression or honors proxy environment variables, so each response is exactly what the peer sent.
func (f *Factory) Client() *http.Client {
	return &http.Client{
		Transport: f.transport(),
		Timeout:   f.options.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (f *Factory) transport() http.RoundTripper {
	if f.quic {
		return &http3.Transport{TLSClientConfig: f.TLSConfig(), DisableCompression: true}
	}
	return &http.Transport{
		Protocols:           f.protocols,
		ForceAttemptHTTP2:   f.forceH2,
		DisableCompression:  true,
		TLSClientConfig:     f.TLSConfig(),
		MaxIdleConnsPerHost: maxIdleConnsPerHost,
		IdleConnTimeout:     idleConnTimeout,
	}
}

// Release gives up everything a client from a Factory holds: its idle connections and, for
// HTTP/3, the socket its transport opened. A client is not to be used after it.
func Release(hc *http.Client) {
	hc.CloseIdleConnections()
	if closer, ok := hc.Transport.(io.Closer); ok {
		_ = closer.Close()
	}
}

// NewClient returns one HTTP client that speaks only p; see Factory.Client for how it behaves.
func NewClient(p Proto, o ClientOptions) (*http.Client, error) {
	f, err := NewFactory(p, o)
	if err != nil {
		return nil, err
	}
	return f.Client(), nil
}

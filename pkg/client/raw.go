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

package client

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/trickstercache/mecone/pkg/check"
	"github.com/trickstercache/mecone/pkg/protocol"
	"github.com/trickstercache/mecone/pkg/rawhttp"
	"github.com/trickstercache/mecone/pkg/testdef"
)

const (
	rawMethod       = "RAW"
	tcp             = "tcp"
	defaultHTTPPort = "80"
	headerEnd       = "\r\n\r\n"
)

// rawTimeout bounds one raw exchange. A proxy that is waiting for the rest of a request it was
// deliberately sent part of never answers, and that should cost seconds, not the run's timeout.
var rawTimeout = 5 * time.Second

var (
	errNoReply    = errors.New("the proxy sent no reply")
	errIncomplete = errors.New("reading response body: the reply is incomplete")
)

// sendRaw writes a step's requests to a connection of their own exactly as the test wrote them,
// and reads what comes back without forgiving anything.
func (via link) sendRaw(ctx context.Context, id string, n int, s *testdef.Step) check.Observation {
	ctx, cancel := context.WithTimeout(ctx, rawTimeout)
	defer cancel()
	start := time.Now()
	conn, err := via.dial(ctx)
	if err != nil {
		return check.Observation{Err: err}
	}
	defer func() { _ = conn.Close() }()
	scope := protocol.Scope{
		Now:      start,
		TestPath: strings.TrimSuffix(via.base.EscapedPath(), "/") + protocol.TestPath(id, ""),
		Host:     via.base.Host,
		Step:     n,
	}
	obs := rawObservation(rawhttp.Do(ctx, conn, rawRequests(s.Raw, scope)))
	obs.Total = time.Since(start)
	return obs
}

// dial opens a connection to the proxy, with TLS when the proxy is reached over https.
func (via link) dial(ctx context.Context) (net.Conn, error) {
	if via.base.Scheme == schemeHTTPS {
		addr := net.JoinHostPort(via.base.Hostname(), cmp.Or(via.base.Port(), defaultHTTPSPort))
		return (&tls.Dialer{Config: via.tls}).DialContext(ctx, tcp, addr)
	}
	addr := net.JoinHostPort(via.base.Hostname(), cmp.Or(via.base.Port(), defaultHTTPPort))
	return new(net.Dialer).DialContext(ctx, tcp, addr)
}

// rawRequests renders each raw request: its templates, the places it stalls, and its method,
// which is whatever its first word is.
func rawRequests(raws []string, scope protocol.Scope) []rawhttp.Request {
	out := make([]rawhttp.Request, len(raws))
	for i, raw := range raws {
		parts, err := protocol.SplitRaw(raw)
		if err != nil {
			// a test's raw request is checked when the test loads; one that slipped by goes as written
			parts = []protocol.RawPart{{Text: raw}}
		}
		for _, part := range parts {
			out[i].Parts = append(out[i].Parts, rawhttp.Part{Bytes: []byte(protocol.ExpandIn(part.Text, scope)), Pause: part.Pause})
		}
		out[i].Method = firstWord(string(out[i].Parts[first].Bytes))
		fillContentLength(out[i].Parts)
	}
	return out
}

// fillContentLength replaces ${content_length} in a rendered request with the number of bytes
// that follow its header section, so a test can declare the true length of content whose size
// depends on what its other templates turned into.
func fillContentLength(parts []rawhttp.Part) {
	var whole []byte
	for _, part := range parts {
		whole = append(whole, part.Bytes...)
	}
	_, body, found := bytes.Cut(whole, []byte(headerEnd))
	if !found {
		return
	}
	length := []byte(strconv.Itoa(len(body)))
	for i := range parts {
		parts[i].Bytes = bytes.ReplaceAll(parts[i].Bytes, []byte(protocol.ContentLengthMark), length)
	}
}

func firstWord(text string) string {
	word, _, _ := strings.Cut(text, " ")
	return word
}

// rawObservation presents what came back as a step's observation: the first reply is the step's
// response, and every reply is kept for expectations about each.
func rawObservation(res rawhttp.Result) check.Observation {
	obs := check.Observation{Close: res.Closed, Extra: res.Extra}
	for _, rep := range res.Replies {
		obs.Replies = append(obs.Replies, check.Observation{
			Status: rep.Status, Header: rep.Header, Trailer: rep.Trailer, Interim: rep.Interim, Body: rep.Body, Proto: rep.Proto,
		})
		obs.Violations = append(obs.Violations, rep.Violations...)
	}
	if len(res.Replies) == none {
		obs.Err = cmp.Or(res.Err, errNoReply)
		return obs
	}
	head := obs.Replies[first]
	obs.Status, obs.Header, obs.Trailer, obs.Interim, obs.Body, obs.Proto = head.Status, head.Header, head.Trailer, head.Interim, head.Body, head.Proto
	if !res.Replies[first].Complete {
		obs.Err = errIncomplete
	}
	return obs
}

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
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/trickstercache/mecone/pkg/check"
	"github.com/trickstercache/mecone/pkg/protocol"
	"github.com/trickstercache/mecone/pkg/rawh3"
	"github.com/trickstercache/mecone/pkg/testdef"
)

const protoHTTP3 = "HTTP/3.0"

// http3Errors names the HTTP/3 error codes a proxy is likely to answer a bad request with.
var http3Errors = map[uint64]string{
	0x100: "H3_NO_ERROR",
	0x101: "H3_GENERAL_PROTOCOL_ERROR",
	0x102: "H3_INTERNAL_ERROR",
	0x105: "H3_FRAME_UNEXPECTED",
	0x106: "H3_FRAME_ERROR",
	0x107: "H3_EXCESSIVE_LOAD",
	0x10b: "H3_REQUEST_REJECTED",
	0x10c: "H3_REQUEST_CANCELLED",
	0x10d: "H3_REQUEST_INCOMPLETE",
	0x10e: "H3_MESSAGE_ERROR",
}

// sendHTTP3 writes a step's frames as HTTP/3: each stream the step names becomes a request
// stream, carrying that stream's field sections and content in the order written.
func (via link) sendHTTP3(ctx context.Context, id string, n int, s *testdef.Step) check.Observation {
	scope := protocol.Scope{Now: time.Now(), TestPath: protocol.TestPath(id, ""), Host: via.base.Host, Step: n, Scheme: via.base.Scheme}
	addr := net.JoinHostPort(via.base.Hostname(), cmp.Or(via.base.Port(), defaultHTTPSPort))
	res, err := rawh3.Do(ctx, addr, via.tls, http3Requests(s.Frames, scope))
	if err != nil {
		return check.Observation{Err: err, Proto: protoHTTP3, H2: &check.H2Observation{}}
	}
	return http3Observation(res)
}

// http3Requests gathers a step's frames into one request per stream, in the order the streams
// first appear.
func http3Requests(described []*testdef.Frame, scope protocol.Scope) []rawh3.Request {
	var order []uint32
	parts := make(map[uint32][]rawh3.Part)
	for _, f := range described {
		if _, seen := parts[f.Stream]; !seen {
			order = append(order, f.Stream)
		}
		part := rawh3.Part{Data: protocol.ResponseBody(protocol.Response{Body: f.Data, BodySize: f.DataSize})}
		if f.Type == testdef.FrameHeaders {
			part = rawh3.Part{Fields: fieldLines(f, scope)}
		}
		parts[f.Stream] = append(parts[f.Stream], part)
	}
	out := make([]rawh3.Request, len(order))
	for i, stream := range order {
		out[i] = rawh3.Request{Parts: parts[stream]}
	}
	return out
}

// http3Observation presents what happened as a step's observation: the reply on the first
// stream is the step's response, and the rest says how that stream and the connection ended.
func http3Observation(res rawh3.Result) check.Observation {
	obs := check.Observation{Proto: protoHTTP3, H2: &check.H2Observation{Closed: res.Closed}}
	if res.ConnError != nil {
		obs.H2.ConnectionError = http3Error(*res.ConnError)
	}
	if len(res.Replies) == none {
		obs.Err = errNoReply
		return obs
	}
	rep := res.Replies[first]
	if rep.Reset != nil {
		obs.H2.StreamError = http3Error(*rep.Reset)
	}
	if rep.Status == none {
		obs.Err = describeHTTP3(obs.H2)
		return obs
	}
	obs.Status, obs.Header, obs.Trailer, obs.Body = rep.Status, rep.Header, rep.Trailer, rep.Body
	return obs
}

func http3Error(code uint64) string {
	if name, known := http3Errors[code]; known {
		return name
	}
	return fmt.Sprintf("H3 error 0x%x", code)
}

func describeHTTP3(seen *check.H2Observation) error {
	switch {
	case seen.StreamError != "":
		return errors.New("the stream was reset with " + seen.StreamError)
	case seen.ConnectionError != "":
		return errors.New("the connection was closed with " + seen.ConnectionError)
	case seen.Closed:
		return errors.New("the connection was closed with no response")
	default:
		return errNoReply
	}
}

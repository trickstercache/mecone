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
	"crypto/tls"
	"net"
	"slices"
	"time"

	"github.com/trickstercache/mecone/pkg/check"
	"github.com/trickstercache/mecone/pkg/proto"
	"github.com/trickstercache/mecone/pkg/protocol"
	"github.com/trickstercache/mecone/pkg/rawh2"
	"github.com/trickstercache/mecone/pkg/testdef"

	"golang.org/x/net/http2"
)

const (
	framesMethod = "FRAMES"
	alpnH2       = "h2"
	protoHTTP2   = "HTTP/2.0"
	firstStream  = 1
	once         = 1
	// frameHeaderLen is the size of a frame header, which is all an empty frame is
	frameHeaderLen = 9
	typeOffset     = 3
	// priorityWeight is the weight octet a scripted PRIORITY frame carries
	priorityWeight = 15
)

var frameTypes = map[string]http2.FrameType{
	testdef.FrameHeaders:      http2.FrameHeaders,
	testdef.FrameContinuation: http2.FrameContinuation,
	testdef.FrameData:         http2.FrameData,
	testdef.FrameSettings:     http2.FrameSettings,
	testdef.FramePing:         http2.FramePing,
	testdef.FrameWindowUpdate: http2.FrameWindowUpdate,
	testdef.FrameRSTStream:    http2.FrameRSTStream,
	testdef.FramePriority:     http2.FramePriority,
	testdef.FrameGoAway:       http2.FrameGoAway,
}

// sendFrames writes a step's HTTP/2 frames to a connection of their own, as the test described
// them, and reports what the proxy did with the stream and the connection.
func (via link) sendFrames(ctx context.Context, id string, n int, s *testdef.Step) check.Observation {
	ctx, cancel := context.WithTimeout(ctx, rawTimeout)
	defer cancel()
	start := time.Now()
	if via.proto == proto.H3 {
		obs := via.sendHTTP3(ctx, id, n, s)
		obs.Total = time.Since(start)
		return obs
	}
	conn, err := via.dialH2(ctx)
	if err != nil {
		return check.Observation{Err: err}
	}
	defer func() { _ = conn.Close() }()
	scope := protocol.Scope{Now: start, TestPath: protocol.TestPath(id, ""), Host: via.base.Host, Step: n, Scheme: via.base.Scheme}
	frames, await := buildFrames(s.Frames, scope)
	res, err := rawh2.Do(ctx, conn, preface(s), frames, await)
	obs := framesObservation(res, await)
	if err != nil {
		obs.Err = err
	}
	obs.Total = time.Since(start)
	return obs
}

// dialH2 opens a connection that will carry HTTP/2: over TLS with ALPN when the proxy is reached
// over https, and otherwise in cleartext with nothing negotiated.
func (via link) dialH2(ctx context.Context) (net.Conn, error) {
	if via.base.Scheme != schemeHTTPS {
		return via.dial(ctx)
	}
	cfg := via.tls.Clone()
	cfg.NextProtos = []string{alpnH2}
	addr := net.JoinHostPort(via.base.Hostname(), cmp.Or(via.base.Port(), defaultHTTPSPort))
	return (&tls.Dialer{Config: cfg}).DialContext(ctx, tcp, addr)
}

// preface is what the step sends before its frames: what any client must, the connection preface
// and an empty SETTINGS frame, unless the test replaces it.
func preface(s *testdef.Step) []byte {
	if s.Preface != nil {
		return []byte(*s.Preface)
	}
	settings := make([]byte, frameHeaderLen)
	settings[typeOffset] = byte(http2.FrameSettings)
	return append([]byte(rawh2.Preface), settings...)
}

// buildFrames turns each described frame into bytes, and lists the streams the step opens,
// whose responses are what it waits for.
func buildFrames(described []*testdef.Frame, scope protocol.Scope) (frames []rawh2.Frame, await []uint32) {
	for _, f := range described {
		built := rawh2.Frame{
			Type:    frameType(f),
			Flags:   frameFlags(f),
			Stream:  f.Stream,
			Payload: framePayload(f, scope),
			Pause:   time.Duration(f.Pause),
		}
		frames = append(frames, slices.Repeat([]rawh2.Frame{built}, max(f.Repeat, once))...)
		if f.Type == testdef.FrameHeaders && !slices.Contains(await, f.Stream) {
			await = append(await, f.Stream)
		}
	}
	return frames, await
}

func frameType(f *testdef.Frame) http2.FrameType {
	if t, named := frameTypes[f.Type]; named {
		return t
	}
	n, _ := f.TypeNumber()
	return http2.FrameType(n)
}

// frameFlags are the flags a frame is written with: the ones the test gave outright, or the ones
// its end_stream, end_headers and ack imply for its type.
func frameFlags(f *testdef.Frame) http2.Flags {
	if f.Flags != nil {
		return http2.Flags(*f.Flags)
	}
	var flags http2.Flags
	if endsHeaders(f) {
		flags |= http2.FlagHeadersEndHeaders
	}
	if f.Ack && (f.Type == testdef.FrameSettings || f.Type == testdef.FramePing) {
		flags |= http2.FlagSettingsAck
	}
	if f.EndStream && f.Type != testdef.FrameContinuation {
		flags |= http2.FlagDataEndStream
	}
	return flags
}

// endsHeaders reports whether a frame that carries field lines is the last of its header block,
// which it is unless the test says more follow.
func endsHeaders(f *testdef.Frame) bool {
	carriesFields := f.Type == testdef.FrameHeaders || f.Type == testdef.FrameContinuation
	return carriesFields && (f.EndHeaders == nil || *f.EndHeaders)
}

// framePayload is the frame's payload: the bytes the test gave outright, or what its type and
// the rest of its description call for.
func framePayload(f *testdef.Frame, scope protocol.Scope) []byte {
	if f.Payload != nil {
		return []byte(*f.Payload)
	}
	switch f.Type {
	case testdef.FrameHeaders, testdef.FrameContinuation:
		return rawh2.EncodeFields(fieldLines(f, scope))
	case testdef.FrameData:
		return protocol.ResponseBody(protocol.Response{Body: f.Data, BodySize: f.DataSize})
	case testdef.FrameSettings:
		return settingsPayload(f.Settings)
	case testdef.FramePing:
		return rawh2.PingPayload()
	default:
		return numberPayload(f)
	}
}

// fieldLines are a header block's lines: those of an ordinary request for the test's URL when
// the frame names a method, then whatever the test wrote, with templates filled in.
func fieldLines(f *testdef.Frame, scope protocol.Scope) []string {
	var lines []string
	if f.Request != "" {
		lines = []string{
			":method: " + f.Request,
			":scheme: " + scope.Scheme,
			":path: " + scope.TestPath,
			":authority: " + scope.Host,
			"mecone-step: " + protocol.ExpandIn("${step}", scope),
		}
	}
	for _, line := range f.Fields {
		lines = append(lines, protocol.ExpandIn(line, scope))
	}
	return lines
}

func settingsPayload(settings []testdef.Setting) []byte {
	pairs := make([]http2.Setting, len(settings))
	for i, s := range settings {
		pairs[i] = http2.Setting{ID: http2.SettingID(s.ID), Val: s.Value}
	}
	return rawh2.Settings(pairs...)
}

// numberPayload is the payload of the frames that carry one number: an increment, an error code,
// or, for PRIORITY and GOAWAY, that number beside the other field the frame has.
func numberPayload(f *testdef.Frame) []byte {
	value := uint32(none)
	if f.Value != nil {
		value = *f.Value
	}
	switch f.Type {
	case testdef.FrameGoAway:
		// the last stream the client saw, which is none, then the error code
		return append(rawh2.Uint32(none), rawh2.Uint32(value)...)
	case testdef.FramePriority:
		return append(rawh2.Uint32(value), priorityWeight)
	case testdef.FrameWindowUpdate, testdef.FrameRSTStream:
		return rawh2.Uint32(value)
	default:
		return nil
	}
}

// framesObservation presents what happened as a step's observation: the response on the first
// stream the step opened is the step's response, and the rest describes the connection.
func framesObservation(res rawh2.Result, await []uint32) check.Observation {
	id := uint32(firstStream)
	if len(await) > none {
		id = slices.Min(await)
	}
	obs := check.Observation{Proto: protoHTTP2, H2: &check.H2Observation{
		Closed: res.Closed, SettingsAcked: res.SettingsAcked, PingAcked: res.PingAcked, Pushed: res.Pushed,
	}}
	if res.GoAway != nil {
		obs.H2.ConnectionError = res.GoAway.String()
	}
	s := res.Streams[id]
	if s != nil && s.Reset != nil {
		obs.H2.StreamError = s.Reset.String()
	}
	if s == nil || s.Status == none {
		obs.Err = res.Describe(id)
		return obs
	}
	obs.Status, obs.Header, obs.Trailer, obs.Body = s.Status, s.Header, s.Trailer, s.Body
	return obs
}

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

package rawh2

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"
)

const (
	testTimeout = 3 * time.Second
	quiet       = 400 * time.Millisecond
	network     = "tcp"
	hello       = "hello"
	firstStream = 1
	nextStream  = 3
	bigBody     = 200000
	shortPause  = 10 * time.Millisecond
	rootPath    = "/"
	describedAs = "described as %v"
	twoSettings = 2
	uint32Len   = 4
	lastByte    = 3
	lowByte     = 0xff
)

// peer starts a server that speaks HTTP/2 without TLS and returns a connection to it.
func peer(t *testing.T) (conn net.Conn, authority string) {
	t.Helper()
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/big":
			_, _ = w.Write(make([]byte, bigBody))
		case "/trailers":
			w.Header().Set("Trailer", "X-Sum")
			w.WriteHeader(http.StatusEarlyHints)
			_, _ = io.WriteString(w, hello)
			w.Header().Set("X-Sum", "abc")
		default:
			_, _ = io.WriteString(w, hello)
		}
	}))
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	ts.Config.Protocols = protocols
	ts.Start()
	t.Cleanup(ts.Close)
	authority = strings.TrimPrefix(ts.URL, "http://")
	conn, err := net.Dial(network, authority)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn, authority
}

func opening() []byte {
	// the preface, then an empty SETTINGS frame: a header naming its type and nothing else
	settings := make([]byte, http2FrameHeaderLen)
	settings[http2TypeOffset] = byte(http2.FrameSettings)
	return append([]byte(Preface), settings...)
}

const (
	http2FrameHeaderLen = 9
	http2TypeOffset     = 3
)

func request(stream uint32, authority, path string, extra ...string) Frame {
	fields := append([]string{":method: GET", ":scheme: http", ":path: " + path, ":authority: " + authority}, extra...)
	return Frame{Type: http2.FrameHeaders, Flags: http2.FlagHeadersEndHeaders | http2.FlagHeadersEndStream, Stream: stream, Payload: EncodeFields(fields)}
}

func exchange(t *testing.T, wait time.Duration, await []uint32, build func(authority string) []Frame) Result {
	t.Helper()
	conn, authority := peer(t)
	ctx, cancel := context.WithTimeout(t.Context(), wait)
	defer cancel()
	res, err := Do(ctx, conn, opening(), build(authority), await)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestRequestAndResponse(t *testing.T) {
	res := exchange(t, testTimeout, []uint32{firstStream}, func(a string) []Frame {
		return []Frame{request(firstStream, a, rootPath)}
	})
	one := res.Streams[firstStream]
	if one == nil || one.Status != http.StatusOK || string(one.Body) != hello || !one.Ended || one.Reset != nil {
		t.Fatalf("stream = %+v", one)
	}
	if !res.SettingsAcked || res.GoAway != nil || res.Closed || res.Pushed {
		t.Errorf("connection = %+v", res)
	}
}

func TestInterimResponseAndTrailers(t *testing.T) {
	res := exchange(t, testTimeout, []uint32{firstStream}, func(a string) []Frame {
		return []Frame{request(firstStream, a, "/trailers")}
	})
	s := res.Streams[firstStream]
	if s == nil || s.Status != http.StatusOK || s.Trailer.Get("x-sum") != "abc" || string(s.Body) != hello {
		t.Errorf("stream with an interim response and trailers = %+v", s)
	}
}

func TestLargeBodyIsNotStalledByFlowControl(t *testing.T) {
	res := exchange(t, testTimeout, []uint32{firstStream}, func(a string) []Frame { return []Frame{request(firstStream, a, "/big")} })
	if s := res.Streams[firstStream]; s == nil || len(s.Body) != bigBody || !s.Ended {
		t.Errorf("large body: %+v", s)
	}
}

func TestMalformedRequestResetsItsStream(t *testing.T) {
	res := exchange(t, testTimeout, []uint32{firstStream}, func(a string) []Frame {
		return []Frame{request(firstStream, a, rootPath, "Upper-Case: 1")}
	})
	s := res.Streams[firstStream]
	if s == nil || s.Reset == nil || *s.Reset != http2.ErrCodeProtocol || s.Status != none {
		t.Fatalf("stream = %+v", s)
	}
	if err := res.Describe(firstStream); err == nil || !strings.Contains(err.Error(), "PROTOCOL_ERROR") {
		t.Errorf(describedAs, err)
	}
}

func TestConnectionErrorAndPing(t *testing.T) {
	// a PING is acknowledged; a WINDOW_UPDATE of zero on the connection ends it
	res := exchange(t, testTimeout, nil, func(string) []Frame {
		return []Frame{
			{Type: http2.FramePing, Payload: PingPayload(), Pause: shortPause},
			{Type: http2.FrameWindowUpdate, Payload: Uint32(none)},
		}
	})
	if !res.PingAcked || res.GoAway == nil || *res.GoAway != http2.ErrCodeProtocol {
		t.Fatalf("connection = %+v", res)
	}
	if err := res.Describe(firstStream); err == nil || !strings.Contains(err.Error(), "GOAWAY PROTOCOL_ERROR") {
		t.Errorf(describedAs, err)
	}
}

func TestSilence(t *testing.T) {
	// nothing to wait for and nothing sent: reading ends when time runs out, with no error
	idle := exchange(t, quiet, nil, func(string) []Frame { return nil })
	if idle.Closed || idle.GoAway != nil || !idle.SettingsAcked {
		t.Errorf("an idle connection = %+v", idle)
	}
	if err := idle.Describe(firstStream); err == nil || !strings.Contains(err.Error(), "no response arrived") {
		t.Errorf(describedAs, err)
	}
}

func TestPeerThatIsNotSpeakingHTTP2(t *testing.T) {
	conn, _ := peer(t)
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	res, err := Do(ctx, conn, []byte("this is not a preface, nor anything else\r\n\r\n"), nil, []uint32{firstStream})
	if err != nil || !res.Closed {
		t.Fatalf("after a bad preface: %+v, %v", res, err)
	}
	if err := res.Describe(firstStream); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Errorf(describedAs, err)
	}
}

func TestWritingFails(t *testing.T) {
	conn, authority := peer(t)
	_ = conn.Close()
	if _, err := Do(t.Context(), conn, opening(), nil, nil); err == nil {
		t.Error("writing a preface to a closed connection reported no error")
	}
	live, _ := peer(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	frames := []Frame{{Type: http2.FramePing, Payload: PingPayload(), Pause: testTimeout}}
	if _, err := Do(ctx, live, opening(), frames, nil); err == nil {
		t.Error("a canceled exchange reported no error")
	}
	closing, _ := peer(t)
	go func() { time.Sleep(shortPause); _ = closing.Close() }()
	slow := []Frame{{Type: http2.FramePing, Payload: PingPayload(), Pause: quiet}, request(firstStream, authority, rootPath)}
	// a connection that goes away while frames are still being written is the peer's answer
	if res, err := Do(t.Context(), closing, opening(), slow, nil); err != nil || !res.Closed {
		t.Errorf("a connection lost part way through: %+v, %v", res, err)
	}
}

type field struct{ name, value string }

func TestSplitField(t *testing.T) {
	for line, want := range map[string]field{
		":method: GET":       {":method", "GET"},
		":path: /a:b":        {":path", "/a:b"},
		"X-Thing:  spaced  ": {"X-Thing", "spaced"},
		"no-value":           {"no-value", ""},
		":authority: h:8080": {":authority", "h:8080"},
	} {
		if name, value := SplitField(line); name != want.name || value != want.value {
			t.Errorf("SplitField(%q) = %q, %q", line, name, value)
		}
	}
}

func TestPayloadHelpers(t *testing.T) {
	settings := Settings(http2.Setting{ID: http2.SettingEnablePush, Val: none}, http2.Setting{ID: http2.SettingInitialWindowSize, Val: bigBody})
	if len(settings) != twoSettings*settingLen || settings[firstStream] != byte(http2.SettingEnablePush) {
		t.Errorf("settings payload = %v", settings)
	}
	if got := Uint32(bigBody); len(got) != uint32Len || got[lastByte] != byte(bigBody&lowByte) {
		t.Errorf("Uint32 = %v", got)
	}
}

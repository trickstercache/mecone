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

package rawhttp

import (
	"context"
	"net"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	testTimeout = 3 * time.Second
	network     = "tcp"
	loopback    = "127.0.0.1:0"
	getRequest  = "GET / HTTP/1.1\r\nHost: test\r\n\r\n"
	headRequest = "HEAD / HTTP/1.1\r\nHost: test\r\n\r\n"
	hello       = "hello"
	one         = 1
	two         = 2
	first       = 0
	second      = 1
	shortPause  = 20 * time.Millisecond
	folded      = "obs-fold"

	plainReply   = "HTTP/1.1 200 OK\r\nContent-Length: 5\r\nX-A: 1\r\nX-A: 2\r\n\r\nhello"
	chunkedReply = "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n3;ext=1\r\nhel\r\n2\r\nlo\r\n0\r\nX-Sum: abc\r\n\r\n"
)

// ending is what a scripted peer does once it has written its reply.
type ending int

const (
	holdsOpen ending = iota
	thenCloses
)

// serve answers one connection: it waits for the request, writes reply, and then either closes
// the connection or holds it open until the test ends.
func serve(t *testing.T, reply string, after ending) net.Conn {
	t.Helper()
	ln, err := net.Listen(network, loopback)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go answer(ln, reply, after, done)
	conn, err := net.Dial(network, ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func answer(ln net.Listener, reply string, after ending, done <-chan struct{}) {
	conn, err := ln.Accept()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	buf := make([]byte, maxLine)
	if _, err := conn.Read(buf); err != nil {
		return
	}
	if _, err := conn.Write([]byte(reply)); err != nil || after == thenCloses {
		return
	}
	<-done
}

func exchange(t *testing.T, reply string, after ending, requests ...Request) Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	return Do(ctx, serve(t, reply, after), requests)
}

func get() Request {
	return Request{Method: http.MethodGet, Parts: []Part{{Bytes: []byte(getRequest)}}}
}

func head() Request {
	return Request{Method: http.MethodHead, Parts: []Part{{Bytes: []byte(headRequest)}}}
}

func TestWellFormedReply(t *testing.T) {
	res := exchange(t, plainReply, holdsOpen, get())
	if res.Err != nil || len(res.Replies) != one || res.Closed || res.Extra != none {
		t.Fatalf("result = %+v", res)
	}
	rep := res.Replies[first]
	want := Reply{Proto: "HTTP/1.1", Status: http.StatusOK, Body: []byte(hello), Complete: true}
	got := Reply{Proto: rep.Proto, Status: rep.Status, Body: rep.Body, Complete: rep.Complete, Violations: rep.Violations}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reply = %+v", rep)
	}
	if lines := rep.Header.Values("X-A"); len(lines) != two {
		t.Errorf("field lines = %v", lines)
	}
}

func TestChunkedReply(t *testing.T) {
	rep := exchange(t, chunkedReply, holdsOpen, get()).Replies[first]
	if string(rep.Body) != hello || !rep.Complete || rep.Trailer.Get("X-Sum") != "abc" || len(rep.Violations) != none {
		t.Errorf("chunked reply = %+v", rep)
	}
}

func TestInterimAndPipelinedReplies(t *testing.T) {
	early := "HTTP/1.1 103 Early Hints\r\nLink: </a>\r\n\r\n" + plainReply
	rep := exchange(t, early, holdsOpen, get()).Replies[first]
	if len(rep.Interim) != one || rep.Interim[first] != http.StatusEarlyHints || rep.Status != http.StatusOK {
		t.Errorf("reply after an interim response = %+v", rep)
	}
	both := exchange(t, plainReply+"HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n", holdsOpen, get(), get())
	if len(both.Replies) != two || both.Replies[second].Status != http.StatusNotFound {
		t.Errorf("pipelined replies = %+v", both.Replies)
	}
}

func TestConnectionEndings(t *testing.T) {
	closed := exchange(t, plainReply, thenCloses, get())
	if !closed.Closed || closed.Extra != none {
		t.Errorf("a connection the peer closed read as %+v", closed)
	}
	// more than was asked for is counted, whatever it is
	extra := exchange(t, plainReply+"surplus", thenCloses, get())
	if extra.Extra != len("surplus") {
		t.Errorf("extra bytes = %d", extra.Extra)
	}
	// a reply that says close ends the reading even when more requests were sent
	saysClose := exchange(t, "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Length: 0\r\n\r\n"+plainReply, thenCloses, get(), get())
	if len(saysClose.Replies) != one || saysClose.Extra != len(plainReply) {
		t.Errorf("after a reply that said close: %+v", saysClose)
	}
}

func TestCloseDelimitedReply(t *testing.T) {
	old := exchange(t, "HTTP/1.0 200 OK\r\n\r\nuntil the end", thenCloses, get())
	if rep := old.Replies[first]; string(rep.Body) != "until the end" || !rep.Complete || !old.Closed {
		t.Errorf("close-delimited reply = %+v", old)
	}
	if !closes(Reply{Proto: "HTTP/1.0"}) || closes(Reply{Proto: "HTTP/1.0", Header: http.Header{fieldConnection: {"keep-alive"}}}) {
		t.Error("an HTTP/1.0 reply ends the connection unless it asks to keep it")
	}
}

func TestBodilessReplies(t *testing.T) {
	res := exchange(t, "HTTP/1.1 200 OK\r\nContent-Length: 5\r\n\r\n", holdsOpen, head())
	if rep := res.Replies[first]; len(rep.Body) != none || !rep.Complete || res.Extra != none {
		t.Errorf("reply to HEAD = %+v", res)
	}
	// content after a reply that can have none is not part of it
	wrong := exchange(t, "HTTP/1.1 204 No Content\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\n", holdsOpen, get())
	if rep := wrong.Replies[first]; len(rep.Violations) != one || wrong.Extra == none {
		t.Errorf("a 204 with content = %+v", wrong)
	}
}

func TestViolations(t *testing.T) {
	for name, tc := range map[string]struct {
		reply, want string
		complete    bool
	}{
		"bare LF":              {"HTTP/1.1 200 OK\nContent-Length: 0\r\n\r\n", "bare LF", true},
		"bare CR":              {"HTTP/1.1 200 OK\r\nX-A: a\rb\r\nContent-Length: 0\r\n\r\n", "bare CR", true},
		"NUL":                  {"HTTP/1.1 200 OK\r\nX-A: a\x00b\r\nContent-Length: 0\r\n\r\n", "NUL", true},
		"obs-fold":             {"HTTP/1.1 200 OK\r\nX-A: a\r\n b\r\nContent-Length: 0\r\n\r\n", folded, true},
		"fold with no field":   {"HTTP/1.1 200 OK\r\n b\r\nContent-Length: 0\r\n\r\n", folded, true},
		"space before colon":   {"HTTP/1.1 200 OK\r\nX-A : a\r\nContent-Length: 0\r\n\r\n", "whitespace between", true},
		"no colon":             {"HTTP/1.1 200 OK\r\nnot a field\r\nContent-Length: 0\r\n\r\n", "no colon", true},
		"bad field name":       {"HTTP/1.1 200 OK\r\nX(A): a\r\nContent-Length: 0\r\n\r\n", "not a token", true},
		"bad version":          {"HTTP/2.0 200 OK\r\nContent-Length: 0\r\n\r\n", "gives the version", true},
		"no reason separator":  {"HTTP/1.1 200\r\nContent-Length: 0\r\n\r\n", "no space after the status code", true},
		"both framings":        {"HTTP/1.1 200 OK\r\nContent-Length: 5\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\n", "both Content-Length and Transfer-Encoding", true},
		"differing lengths":    {"HTTP/1.1 200 OK\r\nContent-Length: 5\r\nContent-Length: 6\r\n\r\nhello", "differing Content-Length", true},
		"length not a number":  {"HTTP/1.1 200 OK\r\nContent-Length: five\r\n\r\n", "not a length", true},
		"bad chunk size":       {"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\nZZ\r\nhello\r\n0\r\n\r\n", "not a hexadecimal number", false},
		"chunk without ending": {"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhelloXX\r\n0\r\n\r\n", "not CRLF", false},
	} {
		res := exchange(t, tc.reply, thenCloses, get())
		if len(res.Replies) != one {
			t.Errorf("%s: %+v", name, res)
			continue
		}
		rep := res.Replies[first]
		if !strings.Contains(strings.Join(rep.Violations, "\n"), tc.want) || rep.Complete != tc.complete {
			t.Errorf("%s: complete = %v, violations = %q", name, rep.Complete, rep.Violations)
		}
	}
}

func TestIncompleteReplies(t *testing.T) {
	for name, reply := range map[string]string{
		"content cut short":    "HTTP/1.1 200 OK\r\nContent-Length: 50\r\n\r\nhello",
		"chunk cut short":      "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n9\r\nhello",
		"no last chunk":        "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n",
		"chunk ending missing": "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello",
		"trailers cut short":   "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n0\r\nX-Sum: a",
	} {
		res := exchange(t, reply, thenCloses, get())
		if len(res.Replies) != one || res.Replies[first].Complete {
			t.Errorf("%s was read as complete: %+v", name, res)
		}
	}
}

func TestMissingReplies(t *testing.T) {
	for name, reply := range map[string]string{
		"nothing at all":        "",
		"not a status line":     "this is not HTTP\r\n\r\n",
		"header section cut":    "HTTP/1.1 200 OK\r\nContent-Length: 5\r\nX-Unfin",
		"status line cut short": "HTTP/1.1 200 OK",
	} {
		if res := exchange(t, reply, thenCloses, get()); res.Err == nil || len(res.Replies) != none {
			t.Errorf("%s gave a reply: %+v", name, res)
		}
	}
}

func TestSendingInParts(t *testing.T) {
	parts := Request{Method: http.MethodGet, Parts: []Part{{Bytes: []byte("GET / HTTP/1.1\r\n"), Pause: shortPause}, {Bytes: []byte("Host: test\r\n\r\n")}}}
	if res := exchange(t, plainReply, holdsOpen, parts); res.Err != nil || len(res.Replies) != one {
		t.Errorf("a request sent in parts: %+v", res)
	}
	// a run that is canceled stops between parts, and a dead connection cannot be written to
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if res := Do(ctx, serve(t, plainReply, holdsOpen), []Request{parts}); res.Err == nil {
		t.Error("a canceled exchange reported no error")
	}
	dead := serve(t, plainReply, holdsOpen)
	_ = dead.Close()
	if res := Do(t.Context(), dead, []Request{get()}); res.Err == nil {
		t.Error("writing to a closed connection reported no error")
	}
}

func TestOversizedChunkIsRefused(t *testing.T) {
	res := exchange(t, "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n7fffffff\r\n", thenCloses, get())
	if len(res.Replies) != one || res.Replies[first].Complete {
		t.Errorf("a chunk larger than any reply may be was accepted: %+v", res)
	}
}

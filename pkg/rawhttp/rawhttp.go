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

// Package rawhttp is an HTTP/1.x client that sends exactly the bytes it is given and reads what
// comes back without forgiving anything. A well-behaved client cannot send a malformed request,
// and repairs or hides much of what a malformed response contains; testing how a proxy handles
// the first, and whether its own output is well formed, needs one that does neither.
package rawhttp

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	none = 0
	// quietPeriod is how long the connection is watched, once the replies are in, to learn
	// whether the peer closes it or sends anything more
	quietPeriod = 300 * time.Millisecond
	// maxBody bounds one reply's content
	maxBody = 16 << 20
	// maxLine bounds a start line or field line
	maxLine = 1 << 20

	crlf     = "\r\n"
	lf       = '\n'
	cr       = '\r'
	nul      = '\x00'
	colon    = ":"
	space    = " "
	chunked  = "chunked"
	closeOpt = "close"

	fieldContentLength    = "Content-Length"
	fieldTransferEncoding = "Transfer-Encoding"
	fieldConnection       = "Connection"
)

// Part is a stretch of bytes to send, and how long to stall after sending it.
type Part struct {
	Bytes []byte
	Pause time.Duration
}

// Request is one request to write: its bytes, in parts, and the method it uses, which decides
// whether its reply has content.
type Request struct {
	Parts  []Part
	Method string
}

// Reply is one response as it arrived.
type Reply struct {
	// Proto is the version in the status line, such as HTTP/1.1.
	Proto  string
	Status int
	// Header holds the field lines by canonical name, for matching; Violations says what was
	// wrong with how they, or anything else in the reply, were written.
	Header  http.Header
	Trailer http.Header
	Body    []byte
	// Interim lists the 1xx responses that came before this one.
	Interim []int
	// Complete is false when the reply's framing was cut short or could not be read.
	Complete   bool
	Violations []string
}

// Result is everything that came back on one connection.
type Result struct {
	Replies []Reply
	// Closed is whether the peer closed the connection after its last reply.
	Closed bool
	// Extra counts bytes that arrived after the last reply that was asked for.
	Extra int
	// Err is why reading stopped early, when it did.
	Err error
}

// Do writes each request to conn in turn without waiting for replies, then reads one reply per
// request. It stops at the deadline of ctx, or when the peer closes the connection.
func Do(ctx context.Context, conn net.Conn, requests []Request) Result {
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	var res Result
	if res.Err = send(ctx, conn, requests); res.Err != nil {
		return res
	}
	br := bufio.NewReaderSize(conn, maxLine)
	res.Replies, res.Err = readReplies(&reader{br: br}, requests)
	res.Closed, res.Extra = settle(conn, br)
	return res
}

// readReplies reads one reply per request, stopping early at a reply that is cut short or that
// ends the connection.
func readReplies(r *reader, requests []Request) ([]Reply, error) {
	var replies []Reply
	for _, req := range requests {
		reply, err := r.reply(req.Method)
		if err != nil {
			return replies, err
		}
		replies = append(replies, reply)
		if !reply.Complete || closes(reply) {
			break
		}
	}
	return replies, nil
}

func send(ctx context.Context, conn net.Conn, requests []Request) error {
	for _, req := range requests {
		if err := sendParts(ctx, conn, req.Parts); err != nil {
			return err
		}
	}
	return nil
}

func sendParts(ctx context.Context, conn net.Conn, parts []Part) error {
	for _, part := range parts {
		if _, err := conn.Write(part.Bytes); err != nil {
			return err
		}
		if !pause(ctx, part.Pause) {
			return ctx.Err()
		}
	}
	return nil
}

func pause(ctx context.Context, d time.Duration) bool {
	if d <= none {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// closes reports whether a reply ends the connection by its own account: it says close, or it
// is an HTTP/1.0 reply that does not ask to keep the connection.
func closes(r Reply) bool {
	options := strings.ToLower(strings.Join(r.Header.Values(fieldConnection), ","))
	if strings.Contains(options, closeOpt) {
		return true
	}
	return r.Proto == "HTTP/1.0" && !strings.Contains(options, "keep-alive")
}

// settle watches the connection briefly after the last reply: an end of stream means the peer
// closed it, silence means it is still open, and bytes mean the peer sent more than was asked for.
func settle(conn net.Conn, br *bufio.Reader) (closed bool, extra int) {
	_ = conn.SetReadDeadline(time.Now().Add(quietPeriod))
	n, err := io.Copy(io.Discard, io.LimitReader(br, maxBody))
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return false, int(n)
	}
	return true, int(n)
}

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

package origin

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/trickstercache/mecone/pkg/protocol"
)

const (
	// maxRequestContent bounds how much of a request's content the origin reads and measures
	maxRequestContent = 16 << 20
	// loggedContent is how much of that content the log keeps verbatim
	loggedContent = 4 << 10

	headerContentEncoding = "Content-Encoding"
	headerContentLength   = "Content-Length"
	headerDate            = "Date"
	headerHost            = "Host"
	headerTransferCoding  = "Transfer-Encoding"
	valueSeparator        = ", "
	nothingSent           = 0
	// truncationPause is how long a response that is cut short stalls before the connection drops
	truncationPause = 250 * time.Millisecond
)

// readContent reads the request's content, as far as it is willing to. A request cut short still
// yields whatever arrived, which is what a test about incomplete requests needs to see.
func readContent(r *http.Request) []byte {
	body, _ := io.ReadAll(io.LimitReader(r.Body, maxRequestContent))
	return body
}

// describeContent records what the origin received as content: its size, a digest of all of it,
// and its first bytes, so a test can check that a proxy forwarded content intact.
func describeContent(le *protocol.LogEntry, body []byte) {
	if len(body) == nothingSent {
		return
	}
	sum := sha256.Sum256(body)
	le.BodySize, le.BodySHA256 = len(body), hex.EncodeToString(sum[:])
	le.Body = string(body[:min(len(body), loggedContent)])
}

// encode labels the response with the content coding its body is sent in, if any.
func encode(resp protocol.Response, h http.Header) []byte {
	if resp.Encoding != noValue {
		h.Set(headerContentEncoding, resp.Encoding)
	}
	return protocol.SentBody(resp)
}

// frame adjusts the header section for the ways a response can be asked to misbehave or to
// arrive in pieces.
func frame(h http.Header, out *recorder, resp protocol.Response) {
	if resp.OmitDate {
		// a nil value stops the server from adding the Date it otherwise would
		h[headerDate] = nil
	}
	switch {
	case resp.ChunkSize > nothingSent:
		// with no length declared and the content flushed in pieces, HTTP/1.1 frames it as chunks
		h.Del(headerContentLength)
	case resp.TruncateAfter > nothingSent:
		// the length of the whole content is promised, and then not delivered
		h.Set(headerContentLength, strconv.Itoa(out.body.Len()))
	default:
	}
}

// writeContent sends the content, in pieces when the response asks for that, and stops short and
// drops the connection when it asks for that.
func writeContent(ctx context.Context, w http.ResponseWriter, body []byte, resp protocol.Response) {
	limit := len(body)
	if resp.TruncateAfter > nothingSent {
		limit = min(limit, resp.TruncateAfter)
	}
	rc := http.NewResponseController(w)
	if !writePieces(ctx, w, rc, body[:limit], resp) {
		return
	}
	if limit < len(body) {
		_ = rc.Flush()
		// a proxy relaying the response as it arrives gets time to pass on what was sent, so that
		// what it does next is about the missing rest and not about which of the two came first
		sleep(ctx, truncationPause)
		panic(http.ErrAbortHandler)
	}
}

// writePieces writes the content whole, or a piece at a time with a pause after each, and
// reports whether all of it was written.
func writePieces(ctx context.Context, w http.ResponseWriter, rc *http.ResponseController, content []byte, resp protocol.Response) bool {
	if resp.ChunkSize <= nothingSent {
		// a status that allows no content rejects the write, and there is then nothing to send
		_, err := w.Write(content)
		return err == nil
	}
	for piece := range slices.Chunk(content, resp.ChunkSize) {
		if _, err := w.Write(piece); err != nil {
			return false
		}
		if !flushAndPause(ctx, rc, resp.ChunkDelayMS) {
			return false
		}
	}
	return true
}

func flushAndPause(ctx context.Context, rc *http.ResponseController, delayMS int64) bool {
	if err := rc.Flush(); err != nil {
		return false
	}
	return delayMS <= noDelay || sleep(ctx, time.Duration(delayMS)*time.Millisecond)
}

// writeRaw takes the connection away from the server and writes bytes to it exactly as given,
// stalling wherever they say to, which is the only way to send what a well-behaved server would not.
func writeRaw(ctx context.Context, w http.ResponseWriter, raw string, scope protocol.Scope) {
	conn, buf, err := http.NewResponseController(w).Hijack()
	if err != nil {
		controlError(w, http.StatusInternalServerError, "a raw response needs an HTTP/1.x connection from the proxy")
		return
	}
	defer func() { _ = conn.Close() }()
	parts, err := protocol.SplitRaw(raw)
	if err != nil {
		// a test's raw response is checked when the test loads; one that slipped by is sent as written
		parts = []protocol.RawPart{{Text: raw}}
	}
	for _, part := range parts {
		if !writePart(ctx, buf, part, scope) {
			return
		}
	}
}

// writePart sends one stretch of a raw response and then stalls for as long as it asks.
func writePart(ctx context.Context, buf *bufio.ReadWriter, part protocol.RawPart, scope protocol.Scope) bool {
	if _, err := buf.WriteString(protocol.ExpandIn(part.Text, scope)); err != nil {
		return false
	}
	if err := buf.Flush(); err != nil {
		return false
	}
	return part.Pause <= noDelay || sleep(ctx, part.Pause)
}

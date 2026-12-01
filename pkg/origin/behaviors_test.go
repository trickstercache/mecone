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
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/trickstercache/mecone/pkg/protocol"
)

const (
	respUndated   = "undated"
	respZipped    = "zipped"
	respPieces    = "pieces"
	respCut       = "cut"
	respCutPieces = "cut-pieces"
	respRaw       = "raw"
	respLinked    = "linked"

	stepUndated   = 1
	stepZipped    = 2
	stepPieces    = 3
	stepCut       = 4
	stepCutPieces = 5
	stepRaw       = 6
	stepLinked    = 7

	alphabet    = "0123456789abcdefghij"
	pieceSize   = 7
	cutAfter    = 5
	rawStatus   = 299
	sentContent = "content the origin must see whole"
	bigContent  = 3 * loggedContent
)

func behavingServer(t *testing.T) (base, id string) {
	t.Helper()
	base, id = newTestServer(t), protocol.NewID()
	putScript(t, base, id, protocol.Script{
		Responses: map[string]protocol.Response{
			respUndated:   {Body: alphabet, OmitDate: true},
			respZipped:    {Body: alphabet, Encoding: protocol.EncodingGzip},
			respPieces:    {Body: alphabet, ChunkSize: pieceSize, ChunkDelayMS: stepUndated},
			respCut:       {Body: alphabet, TruncateAfter: cutAfter},
			respCutPieces: {Body: alphabet, ChunkSize: pieceSize, TruncateAfter: pieceSize + cutAfter},
			respRaw:       {Raw: "HTTP/1.1 299 Odd\r\nContent-Length: 2\r\nX-Path: ${test_path}\r\n\r\nh${pause:20ms}i"},
			respLinked:    {Headers: []string{"Location: ${test_path}/member"}, Body: alphabet},
		},
		Steps: map[int]string{
			stepUndated: respUndated, stepZipped: respZipped, stepPieces: respPieces, stepCut: respCut,
			stepCutPieces: respCutPieces, stepRaw: respRaw, stepLinked: respLinked,
		},
	})
	return base, id
}

func TestOmitDate(t *testing.T) {
	base, id := behavingServer(t)
	resp, body := doStep(t, http.MethodGet, base+protocol.TestPath(id, noFile), stepUndated)
	if _, dated := resp.Header[headerDate]; dated || body != alphabet {
		t.Errorf("Date = %q, body = %q", resp.Header.Get(headerDate), body)
	}
}

func TestEncoding(t *testing.T) {
	base, id := behavingServer(t)
	// naming the coding ourselves stops the client from undoing it behind our back
	resp, body := doStep(t, http.MethodGet, base+protocol.TestPath(id, noFile), stepZipped, "Accept-Encoding: gzip")
	if resp.Header.Get(headerContentEncoding) != protocol.EncodingGzip {
		t.Fatalf("Content-Encoding = %q", resp.Header.Get(headerContentEncoding))
	}
	zr, err := gzip.NewReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil || string(plain) != alphabet {
		t.Errorf("decoded body = %q, %v", plain, err)
	}
	// content that is not asked to be encoded is left as it is
	if got := encode(protocol.Response{Body: alphabet}, make(http.Header)); string(got) != alphabet {
		t.Errorf("unencoded body = %q", got)
	}
}

func TestChunkedResponse(t *testing.T) {
	base, id := behavingServer(t)
	resp, body := doStep(t, http.MethodGet, base+protocol.TestPath(id, noFile), stepPieces)
	if body != alphabet || !strings.Contains(strings.Join(resp.TransferEncoding, ","), "chunked") || resp.ContentLength >= nothingSent {
		t.Errorf("body = %q, transfer coding = %v, length = %d", body, resp.TransferEncoding, resp.ContentLength)
	}
}

// cutShort requests a response the origin cuts short, and returns what arrived of it.
func cutShort(t *testing.T, url string, step int) (resp *http.Response, got string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(protocol.HeaderStep, strconv.Itoa(step))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(resp.Body)
	if err == nil {
		t.Errorf("a response cut short at step %d was read to the end without error", step)
	}
	if err := resp.Body.Close(); err != nil {
		t.Logf("closing a cut-short body: %v", err)
	}
	return resp, string(b)
}

func TestTruncatedResponses(t *testing.T) {
	base, id := behavingServer(t)
	url := base + protocol.TestPath(id, noFile)
	// the whole length is promised and only part of it delivered
	resp, got := cutShort(t, url, stepCut)
	if resp.ContentLength != int64(len(alphabet)) || got != alphabet[:cutAfter] {
		t.Errorf("declared %d bytes and sent %q", resp.ContentLength, got)
	}
	// a chunked response loses its last chunk instead
	_, got = cutShort(t, url, stepCutPieces)
	if got != alphabet[:pieceSize+cutAfter] {
		t.Errorf("chunked response sent %q before stopping", got)
	}
}

func TestRawResponse(t *testing.T) {
	base, id := behavingServer(t)
	resp, body := doStep(t, http.MethodGet, base+protocol.TestPath(id, noFile), stepRaw)
	if resp.StatusCode != rawStatus || body != "hi" || resp.Header.Get("X-Path") != protocol.TestPath(id, noFile) {
		t.Errorf("status = %d, body = %q, X-Path = %q", resp.StatusCode, body, resp.Header.Get("X-Path"))
	}
	if log := getLog(t, base, id); len(log) != firstSeq || log[stepUnscripted].Response != respRaw {
		t.Errorf("log = %+v", log)
	}
	// a connection that cannot be taken over, as with HTTP/2, gets an error it can read
	rec := httptest.NewRecorder()
	writeRaw(t.Context(), rec, "HTTP/1.1 200 OK\r\n\r\n", protocol.Scope{})
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("raw over a connection that cannot be hijacked: status %d", rec.Code)
	}
}

func TestTestPathInResponses(t *testing.T) {
	base, id := behavingServer(t)
	resp, _ := doStep(t, http.MethodGet, base+protocol.TestPath(id, noFile), stepLinked)
	if got, want := resp.Header.Get("Location"), protocol.TestPath(id, "member"); got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
}

func TestRequestContentIsLogged(t *testing.T) {
	base, id := behavingServer(t)
	url := base + protocol.TestPath(id, noFile)
	resp, _ := do(t, http.MethodPost, url, strings.NewReader(sentContent), protocol.HeaderStep+": "+strconv.Itoa(stepLinked))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	sized := getLog(t, base, id)[stepUnscripted]
	want := protocol.LogEntry{Body: sentContent, BodySize: len(sentContent), ContentLength: int64(len(sentContent)), Version: "HTTP/1.1"}
	got := protocol.LogEntry{Body: sized.Body, BodySize: sized.BodySize, ContentLength: sized.ContentLength, Version: sized.Version}
	if !reflect.DeepEqual(got, want) || sized.BodySHA256 == noValue || sized.Remote == noValue {
		t.Errorf("sized request logged as %+v", sized)
	}
	if _, coded := sized.Header[headerTransferCoding]; coded {
		t.Errorf("a sized request was recorded with a transfer coding: %v", sized.Header)
	}
}

func TestChunkedRequestContentIsLogged(t *testing.T) {
	base, id := behavingServer(t)
	sendChunked(t, base+protocol.TestPath(id, noFile), bigContent)
	chunked := getLog(t, base, id)[stepUnscripted]
	// content sent in chunks declares no length, is measured whole, and is kept only in part
	if chunked.BodySize != bigContent || len(chunked.Body) != loggedContent || chunked.ContentLength >= nothingSent {
		t.Errorf("chunked request: %d bytes, %d kept, declared %d", chunked.BodySize, len(chunked.Body), chunked.ContentLength)
	}
	if chunked.Header.Get(headerTransferCoding) != "chunked" || chunked.Trailer.Get("X-Sum") != "abc" {
		t.Errorf("transfer coding = %v, trailer = %v", chunked.TransferEncoding, chunked.Trailer)
	}
}

// sendChunked posts content of unknown length, followed by a trailer.
func sendChunked(t *testing.T, url string, size int) {
	t.Helper()
	body := struct{ io.Reader }{bytes.NewReader(bytes.Repeat([]byte("z"), size))}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(protocol.HeaderStep, strconv.Itoa(stepLinked))
	req.Trailer = http.Header{"X-Sum": {"abc"}}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
}

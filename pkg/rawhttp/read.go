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
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/textproto"
	"regexp"
	"strconv"
	"strings"
)

const (
	statusFields = 3
	versionField = 0
	codeField    = 1
	// a status line has at least a version and a status code
	fewestFields  = 2
	lastOne       = 1
	afterFirst    = 1
	decimal       = 10
	interimBelow  = 200
	hexBase       = 16
	intBits       = 63
	noContentLen  = -1
	emptyLine     = ""
	chunkExtStart = ";"
)

var (
	versionPattern = regexp.MustCompile(`^HTTP/1\.[01]$`)
	codePattern    = regexp.MustCompile(`^[0-9]{3}$`)
	tokenPattern   = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")
	errNoReply     = errors.New("the connection ended before any reply")
)

type reader struct {
	br *bufio.Reader
}

// reply reads one final response, noting any 1xx responses that precede it.
func (r *reader) reply(method string) (Reply, error) {
	var interim []int
	for {
		rep, err := r.head()
		if err != nil {
			return rep, err
		}
		if rep.Status >= interimBelow || rep.Status == http.StatusSwitchingProtocols {
			rep.Interim = interim
			r.content(&rep, method)
			return rep, nil
		}
		interim = append(interim, rep.Status)
	}
}

// head reads a status line and the header section that follows it.
func (r *reader) head() (Reply, error) {
	rep := Reply{Header: make(http.Header)}
	line, err := r.line(&rep)
	if err != nil {
		return rep, errNoReply
	}
	if err := rep.statusLine(line); err != nil {
		return rep, err
	}
	rep.Header, err = r.fields(&rep)
	return rep, err
}

// line reads up to a line feed and returns what came before the line ending, noting an ending
// that is not CRLF and a carriage return or NUL anywhere else in the line.
func (r *reader) line(rep *Reply) (string, error) {
	raw, err := r.br.ReadString(lf)
	if err != nil {
		return raw, err
	}
	text := strings.TrimSuffix(raw, string(lf))
	if !strings.HasSuffix(text, string(cr)) {
		rep.violate("a line ends with a bare LF, not CRLF: %q", text)
	}
	text = strings.TrimSuffix(text, string(cr))
	if strings.ContainsRune(text, cr) {
		rep.violate("a line holds a bare CR: %q", text)
	}
	if strings.ContainsRune(text, nul) {
		rep.violate("a line holds a NUL: %q", text)
	}
	return text, nil
}

func (rep *Reply) violate(format string, args ...any) {
	rep.Violations = append(rep.Violations, fmt.Sprintf(format, args...))
}

func (rep *Reply) statusLine(line string) error {
	parts := strings.SplitN(line, space, statusFields)
	if len(parts) < fewestFields || !codePattern.MatchString(parts[codeField]) {
		return fmt.Errorf("what arrived is not an HTTP status line: %q", line)
	}
	rep.Proto = parts[versionField]
	rep.Status, _ = strconv.Atoi(parts[codeField])
	if !versionPattern.MatchString(rep.Proto) {
		rep.violate("the status line gives the version as %q", rep.Proto)
	}
	if len(parts) < statusFields {
		rep.violate("the status line has no space after the status code: %q", line)
	}
	return nil
}

// fields reads field lines up to the empty line that ends a section, into a header keyed by
// canonical name. A line that is not a valid field line is noted and, where it can be, still read.
func (r *reader) fields(rep *Reply) (http.Header, error) {
	h := make(http.Header)
	last := emptyLine
	for {
		line, err := r.line(rep)
		if err != nil {
			return h, errors.New("the reply ended inside its header section")
		}
		if line == emptyLine {
			return h, nil
		}
		last = rep.field(h, line, last)
	}
}

// field adds one line to h and returns the name it belongs to, for a folded line that follows.
func (rep *Reply) field(h http.Header, line, last string) string {
	if strings.HasPrefix(line, space) || strings.HasPrefix(line, "\t") {
		rep.violate("a field line is folded onto the next (obs-fold): %q", line)
		if values := h[last]; len(values) > none {
			values[len(values)-lastOne] += space + strings.TrimSpace(line)
		}
		return last
	}
	name, value, found := strings.Cut(line, colon)
	if !found {
		rep.violate("a field line has no colon: %q", line)
		return last
	}
	if trimmed := strings.TrimRight(name, " \t"); trimmed != name {
		rep.violate("whitespace between a field name and its colon: %q", line)
		name = trimmed
	}
	if !tokenPattern.MatchString(name) {
		rep.violate("a field name is not a token: %q", name)
	}
	key := textproto.CanonicalMIMEHeaderKey(name)
	h[key] = append(h[key], strings.Trim(value, " \t"))
	return key
}

// framing is how a reply says its content is delimited.
type framing struct {
	chunked  bool
	declared bool
	length   int64
}

// content reads the reply's content by the framing its header section declares.
func (r *reader) content(rep *Reply, method string) {
	f := rep.framing()
	switch {
	case bodiless(rep.Status, method):
		rep.Complete = true
	case f.chunked:
		rep.Complete = r.chunks(rep)
	case f.declared:
		rep.Body, rep.Complete = r.exactly(f.length)
	default:
		// with no length declared the content runs until the peer closes the connection
		rep.Body, _ = io.ReadAll(io.LimitReader(r.br, maxBody))
		rep.Complete = true
	}
}

// framing reads the reply's framing fields, noting the combinations a sender must not produce.
func (rep *Reply) framing() framing {
	var f framing
	f.chunked = strings.Contains(strings.ToLower(strings.Join(rep.Header.Values(fieldTransferEncoding), ",")), chunked)
	f.length, f.declared = rep.declaredLength()
	if f.chunked && f.declared {
		rep.violate("the reply carries both Content-Length and Transfer-Encoding")
	}
	if f.chunked && rep.Status == http.StatusNoContent {
		rep.violate("a 204 reply carries Transfer-Encoding")
	}
	return f
}

func bodiless(status int, method string) bool {
	return method == http.MethodHead || status == http.StatusNoContent || status == http.StatusNotModified ||
		status == http.StatusSwitchingProtocols
}

// declaredLength reads Content-Length, noting lines that disagree or are not a number.
func (rep *Reply) declaredLength() (int64, bool) {
	values := rep.Header.Values(fieldContentLength)
	if len(values) == none {
		return noContentLen, false
	}
	n, err := strconv.ParseInt(values[none], decimal, intBits)
	if err != nil || n < none {
		rep.violate("Content-Length is %q, which is not a length", values[none])
		return noContentLen, false
	}
	for _, other := range values[afterFirst:] {
		if other != values[none] {
			rep.violate("the reply carries differing Content-Length values: %q", values)
		}
	}
	return n, true
}

func (r *reader) exactly(n int64) ([]byte, bool) {
	body, err := io.ReadAll(io.LimitReader(r.br, min(n, maxBody)))
	return body, err == nil && int64(len(body)) == n
}

// chunks reads chunked content and its trailer section, and reports whether it was all there
// and all well formed.
func (r *reader) chunks(rep *Reply) bool {
	var body bytes.Buffer
	for {
		size, err := r.chunkSize(rep)
		if err != nil {
			rep.Body = body.Bytes()
			return false
		}
		if size == none {
			break
		}
		if !r.chunkData(rep, &body, size) {
			rep.Body = body.Bytes()
			return false
		}
	}
	rep.Body = body.Bytes()
	trailer, err := r.fields(rep)
	rep.Trailer = trailer
	return err == nil
}

func (r *reader) chunkSize(rep *Reply) (int64, error) {
	line, err := r.line(rep)
	if err != nil {
		return none, err
	}
	digits, _, _ := strings.Cut(line, chunkExtStart)
	size, err := strconv.ParseInt(strings.TrimSpace(digits), hexBase, intBits)
	if err != nil || size < none || strings.TrimSpace(digits) != digits {
		rep.violate("a chunk size is not a hexadecimal number: %q", line)
		return none, errors.New("unreadable chunk size")
	}
	return size, nil
}

func (r *reader) chunkData(rep *Reply, body *bytes.Buffer, size int64) bool {
	if int64(body.Len())+size > maxBody {
		return false
	}
	if _, err := io.CopyN(body, r.br, size); err != nil {
		return false
	}
	end, err := r.line(rep)
	if err != nil {
		return false
	}
	if end != emptyLine {
		rep.violate("chunk data is followed by %q, not CRLF", end)
		return false
	}
	return true
}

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

package check

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"regexp"
	"slices"
	"strconv"

	"github.com/trickstercache/mecone/pkg/protocol"
	"github.com/trickstercache/mecone/pkg/testdef"
)

const (
	contentEncoding = "Content-Encoding"
	contentType     = "Content-Type"
	contentRange    = "Content-Range"
	byteranges      = "multipart/byteranges"
	boundaryParam   = "boundary"
	unknownLength   = "*"
	// the submatches of a Content-Range: everything, first byte, last byte, complete length
	rangeFields = 4
	rangeFirst  = 1
	rangeLast   = 2
	rangeLength = 3
)

var contentRangePattern = regexp.MustCompile(`^bytes ([0-9]+)-([0-9]+)/([0-9]+|\*)$`)

// checkBodyParts reads the body as multipart/byteranges and checks every part against the
// scripted response it is a range of: the part must hold the bytes its Content-Range claims.
func checkBodyParts(e *testdef.Expect, o Observation, t *testdef.Test) []string {
	if e.BodyPartsOf == matched {
		return nil
	}
	mediaType, params, err := mime.ParseMediaType(o.Header.Get(contentType))
	if err != nil || mediaType != byteranges {
		return []string{fmt.Sprintf("response is not multipart/byteranges: Content-Type is %q", o.Header.Get(contentType))}
	}
	whole := protocol.ResponseBody(t.Responses[e.BodyPartsOf].Wire())
	parts, msgs := readParts(multipart.NewReader(bytes.NewReader(o.Body), params[boundaryParam]), whole)
	if parts == none && len(msgs) == none {
		return []string{"the multipart body holds no parts"}
	}
	return append(msgs, checkCount("the multipart body has parts", e.BodyParts, parts)...)
}

// readParts checks each part in turn and counts them; a body that stops being readable ends it.
func readParts(r *multipart.Reader, whole []byte) (parts int, msgs []string) {
	for {
		part, err := r.NextRawPart()
		if errors.Is(err, io.EOF) {
			return parts, msgs
		}
		if err != nil {
			return parts, append(msgs, "multipart body cannot be read: "+err.Error())
		}
		parts++
		if msg := readPart(part, whole); msg != matched {
			msgs = append(msgs, fmt.Sprintf("part %d: %s", parts, msg))
		}
	}
}

func readPart(part *multipart.Part, whole []byte) string {
	got, err := io.ReadAll(part)
	if err != nil {
		return "cannot be read: " + err.Error()
	}
	return checkPart(part.Header.Get(contentRange), got, whole)
}

// checkPart compares one part with the bytes of the whole that its Content-Range names.
func checkPart(claimed string, got, whole []byte) string {
	m := contentRangePattern.FindStringSubmatch(claimed)
	if len(m) != rangeFields {
		return fmt.Sprintf("Content-Range is %q, which is not a byte range", claimed)
	}
	first, last := atoi(m[rangeFirst]), atoi(m[rangeLast])
	switch {
	case first > last || last >= len(whole):
		return fmt.Sprintf("Content-Range %q is not within the %d bytes of the representation", claimed, len(whole))
	case m[rangeLength] != unknownLength && atoi(m[rangeLength]) != len(whole):
		return fmt.Sprintf("Content-Range %q gives a complete length other than %d", claimed, len(whole))
	case !bytes.Equal(got, whole[first:last+firstStep]):
		return fmt.Sprintf("holds %s, which is not bytes %d-%d of the representation", preview(got), first, last)
	default:
		return matched
	}
}

// atoi reads digits the pattern has already matched; a number too large to hold is out of any range.
func atoi(digits string) int {
	n, err := strconv.Atoi(digits)
	if err != nil {
		return int(^uint(none) >> firstStep)
	}
	return n
}

// checkRaw checks what only a raw step can show: whether everything the proxy wrote was well
// formed, and what each of several replies on one connection was.
func checkRaw(e *testdef.Expect, o Observation, seen scene) []string {
	return slices.Concat(checkNoInterim(e, o), checkWellFormed(e, o), checkReplies(e, o, seen))
}

func checkNoInterim(e *testdef.Expect, o Observation) []string {
	if !e.NoInterim || len(o.Interim) == none {
		return nil
	}
	return []string{fmt.Sprintf("interim responses %v came before the final one, and none may", o.Interim)}
}

func checkWellFormed(e *testdef.Expect, o Observation) []string {
	if !e.WellFormed {
		return nil
	}
	var msgs []string
	for _, v := range o.Violations {
		msgs = append(msgs, "what the proxy wrote is not well formed: "+v)
	}
	if o.Extra > none {
		msgs = append(msgs, fmt.Sprintf("%d bytes arrived after the last reply", o.Extra))
	}
	return msgs
}

func checkReplies(e *testdef.Expect, o Observation, seen scene) []string {
	if len(e.Replies) == none {
		return nil
	}
	if len(o.Replies) != len(e.Replies) {
		return []string{fmt.Sprintf("the connection carried %d replies, want %d", len(o.Replies), len(e.Replies))}
	}
	var msgs []string
	for i, want := range e.Replies {
		for _, msg := range evaluateOwn(want, o.Replies[i], seen) {
			msgs = append(msgs, fmt.Sprintf("reply %d: %s", i+firstStep, msg))
		}
	}
	return msgs
}

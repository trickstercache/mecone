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
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/trickstercache/mecone/pkg/protocol"
	"github.com/trickstercache/mecone/pkg/testdef"
)

// maxDecoded bounds how much a compressed body may expand to before it is compared.
const maxDecoded = 64 << 20

// checkArrival checks how the response arrived rather than what its fields say: how many lines a
// field came on, its length, its HTTP version, whether it ends the connection, how long it took,
// and how it compares with an earlier step's.
func checkArrival(e *testdef.Expect, o Observation, seen scene) []string {
	return slices.Concat(
		checkLineCounts("response", e.HeaderLines, o.Header),
		checkSameAs(e.SameAs, o, seen.steps),
		checkBodySize(e.BodySize, o.Body),
		checkBodyOf(e.BodyOf, o, seen.test),
		checkContentOf(e.ContentOf, o, seen.test),
		checkBodyParts(e, o, seen.test),
		checkOptional("HTTP version", o.Proto, e.HTTPVersion),
		checkClose(e.ConnectionClose, o.Close),
		checkElapsed(e.Elapsed, o.Total),
	)
}

// checkLineCounts counts the separate lines a field arrived on. Mecone otherwise compares the
// combined value, in which two lines and one merged line are indistinguishable.
func checkLineCounts(where string, want map[string]testdef.Count, h http.Header) []string {
	var msgs []string
	for name, count := range want {
		if got := len(h.Values(name)); !count.Allows(got) {
			msgs = append(msgs, fmt.Sprintf("%s field %s arrived on %d line(s), want %s", where, name, got, count))
		}
	}
	// a map has no order, and the same failures should read the same on every run
	slices.Sort(msgs)
	return msgs
}

func checkSameAs(want *testdef.SameAs, o Observation, steps []Observation) []string {
	if want == nil || want.Step > len(steps) {
		return nil
	}
	earlier := steps[want.Step-firstStep]
	var msgs []string
	for _, name := range want.Headers {
		was, is := strings.Join(earlier.Header.Values(name), valueSep), strings.Join(o.Header.Values(name), valueSep)
		if was != is {
			msgs = append(msgs, fmt.Sprintf("response field %s is %q, but step %d had %q", name, is, want.Step, was))
		}
	}
	return msgs
}

func checkBodySize(want *int, got []byte) []string {
	if want == nil || len(got) == *want {
		return nil
	}
	return []string{fmt.Sprintf("body is %d bytes, want %d", len(got), *want)}
}

// checkBodyOf compares the body with what the origin sent for a scripted response, saying where
// they part rather than printing either, since this is how bodies too large to write are checked.
func checkBodyOf(name string, o Observation, t *testdef.Test) []string {
	if name == matched {
		return nil
	}
	return sameBytes("body", o.Body, protocol.SentBody(t.Responses[name].Wire()), name)
}

// checkContentOf compares the body with a scripted response's content once the content coding the
// response names has been removed, so it holds whoever compressed the content, or decompressed it.
func checkContentOf(name string, o Observation, t *testdef.Test) []string {
	if name == matched {
		return nil
	}
	got, err := decoded(o.Body, o.Header.Get(contentEncoding))
	if err != nil {
		return []string{"content cannot be decoded to compare it: " + err.Error()}
	}
	return sameBytes("decoded content", got, protocol.ResponseBody(t.Responses[name].Wire()), name)
}

func sameBytes(what string, got, want []byte, name string) []string {
	if bytes.Equal(got, want) {
		return nil
	}
	return []string{fmt.Sprintf("%s is %d bytes and differs from the %d bytes of response %q from byte %d on",
		what, len(got), len(want), name, commonPrefix(got, want))}
}

// decoded removes a content coding from a body; gzip is the only one Mecone asks a proxy for.
func decoded(body []byte, coding string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(coding)) {
	case matched, "identity":
		return body, nil
	case protocol.EncodingGzip, "x-gzip":
		zr, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		return io.ReadAll(io.LimitReader(zr, maxDecoded))
	default:
		return nil, fmt.Errorf("content coding %q is not one that can be decoded here", coding)
	}
}

func commonPrefix(a, b []byte) int {
	n := min(len(a), len(b))
	for i := range n {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

// checkOptional applies an expected value, exact or pattern, only when the test wrote one.
func checkOptional(name, got, want string) []string {
	if want == matched {
		return nil
	}
	if ok, msg := matchValue(name, got, want); !ok {
		return []string{msg}
	}
	return nil
}

func checkClose(want *bool, got bool) []string {
	switch {
	case want == nil || *want == got:
		return nil
	case *want:
		return []string{"the response leaves the connection open, but it must end it"}
	default:
		return []string{"the response ends the connection, but it must leave it open"}
	}
}

func checkElapsed(want *testdef.Elapsed, got time.Duration) []string {
	switch {
	case want == nil:
		return nil
	case got < time.Duration(want.Min):
		return []string{fmt.Sprintf("the request took %s, want at least %s", got.Round(time.Millisecond), time.Duration(want.Min))}
	case want.Max > noBound && got > time.Duration(want.Max):
		return []string{fmt.Sprintf("the request took %s, want at most %s", got.Round(time.Millisecond), time.Duration(want.Max))}
	default:
		return nil
	}
}

// checkForwardedContent checks the content, trailers, HTTP version and field lines of the first
// request the step caused to reach the origin.
func checkForwardedContent(e *testdef.Expect, seen scene) []string {
	forwarded := seen.forwarded
	if e.ForwardedBody == nil && e.ForwardedBodySize == nil && !e.ForwardedBodyIntact && e.ForwardedVersion == matched &&
		len(e.ForwardedTrailers)+len(e.ForwardedHeaderLines) == none {
		return nil
	}
	if len(forwarded) == none {
		return []string{"the request never reached the origin, so the content it was forwarded with cannot be checked"}
	}
	got := forwarded[first]
	return slices.Concat(
		checkForwardedBody(e.ForwardedBody, got),
		checkForwardedSize(e.ForwardedBodySize, got.BodySize),
		checkIntact(e, seen.step, got),
		matchAll("forwarded trailer", e.ForwardedTrailers, got.Trailer),
		checkOptional("forwarded HTTP version", got.Version, e.ForwardedVersion),
		checkLineCounts("forwarded", e.ForwardedHeaderLines, got.Header),
	)
}

func checkForwardedBody(want *string, got protocol.LogEntry) []string {
	if want == nil || got.Body == *want {
		return nil
	}
	return []string{fmt.Sprintf("forwarded content is %s, want %q", preview([]byte(got.Body)), *want)}
}

func checkForwardedSize(want *int, got int) []string {
	if want == nil || got == *want {
		return nil
	}
	return []string{fmt.Sprintf("forwarded content is %d bytes, want %d", got, *want)}
}

// checkIntact compares the content the origin received with the content the step sent, by length
// and digest, which is how content too large to keep in the origin's record is checked.
func checkIntact(e *testdef.Expect, s *testdef.Step, got protocol.LogEntry) []string {
	if !e.ForwardedBodyIntact {
		return nil
	}
	sent := protocol.ResponseBody(protocol.Response{Body: s.Body, BodySize: s.BodySize})
	sum := sha256.Sum256(sent)
	switch {
	case got.BodySize != len(sent):
		return []string{fmt.Sprintf("the origin received %d bytes of content, but %d were sent", got.BodySize, len(sent))}
	case len(sent) > none && got.BodySHA256 != hex.EncodeToString(sum[:]):
		return []string{fmt.Sprintf("the origin received %d bytes of content, as many as were sent, but not the same bytes", got.BodySize)}
	default:
		return nil
	}
}

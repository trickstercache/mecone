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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/trickstercache/mecone/pkg/protocol"
	"github.com/trickstercache/mecone/pkg/testdef"
)

const (
	setCookie    = "Set-Cookie"
	dateField    = "Date"
	earlierDate  = "Mon, 30 Nov 2026 10:00:00 GMT"
	laterDate    = "Mon, 30 Nov 2026 10:00:05 GMT"
	bigResponse  = "big"
	bigSize      = 4096
	partWay      = 1000
	http11       = "HTTP/1.1"
	http10       = "HTTP/1.0"
	sentBody     = "name=value"
	quick        = 20 * time.Millisecond
	slow         = 2 * time.Second
	bound        = testdef.Duration(500 * time.Millisecond)
	checksum     = "X-Sum"
	storedStep   = 1
	missingStep  = 9
	twoResponses = 2
	lineBreak    = "\n"
)

func okWith(h http.Header) Observation {
	return Observation{Status: http.StatusOK, Header: h}
}

func cookieLines(n int) map[string]testdef.Count {
	return map[string]testdef.Count{setCookie: *exactly(n)}
}

func TestHeaderLines(t *testing.T) {
	two := &testdef.Expect{HeaderLines: cookieLines(twice)}
	runCases(t, []stepCase{
		{"each line arrived separately", two, okWith(http.Header{setCookie: {"a=1", "b=2"}}), nil, passes},
		{"the lines were merged into one", two, okWith(http.Header{setCookie: {"a=1, b=2"}}), nil, "response field Set-Cookie arrived on 1 line(s), want exactly 2"},
		{"the field is missing", two, okWith(nil), nil, "arrived on 0 line(s)"},
	})
}

func TestBodySizeAndVersion(t *testing.T) {
	sized := &testdef.Expect{BodySize: new(twice)}
	ok := Observation{Status: http.StatusOK, Body: []byte("hi"), Proto: http11}
	short := Observation{Status: http.StatusOK, Body: []byte("h"), Proto: http10}
	runCases(t, []stepCase{
		{"the body has the expected length", sized, ok, nil, passes},
		{"the body is short", sized, short, nil, "body is 1 bytes, want 2"},
		{"the version is the one expected", &testdef.Expect{HTTPVersion: http11}, ok, nil, passes},
		{"the version is another", &testdef.Expect{HTTPVersion: http11}, short, nil, `HTTP version is "HTTP/1.0"`},
		{"the version matches a pattern", &testdef.Expect{HTTPVersion: `~^HTTP/1\.`}, short, nil, passes},
	})
}

func TestConnectionClose(t *testing.T) {
	closing, open := Observation{Status: http.StatusOK, Close: true}, Observation{Status: http.StatusOK}
	runCases(t, []stepCase{
		{"it must close and does", &testdef.Expect{ConnectionClose: new(true)}, closing, nil, passes},
		{"it must close and stays open", &testdef.Expect{ConnectionClose: new(true)}, open, nil, "leaves the connection open"},
		{"it must stay open and does", &testdef.Expect{ConnectionClose: new(false)}, open, nil, passes},
		{"it must stay open and closes", &testdef.Expect{ConnectionClose: new(false)}, closing, nil, "ends the connection"},
	})
}

func TestElapsed(t *testing.T) {
	took := func(d time.Duration) Observation { return Observation{Status: http.StatusOK, Total: d} }
	runCases(t, []stepCase{
		{"within the upper bound", &testdef.Expect{Elapsed: &testdef.Elapsed{Max: bound}}, took(quick), nil, passes},
		{"over the upper bound", &testdef.Expect{Elapsed: &testdef.Elapsed{Max: bound}}, took(slow), nil, "the request took 2s, want at most 500ms"},
		{"over the lower bound", &testdef.Expect{Elapsed: &testdef.Elapsed{Min: bound}}, took(slow), nil, passes},
		{"under the lower bound", &testdef.Expect{Elapsed: &testdef.Elapsed{Min: bound}}, took(quick), nil, "the request took 20ms, want at least 500ms"},
	})
}

// laterStepMessages evaluates a test nothing was forwarded for and joins its failures.
func laterStepMessages(tt *testdef.Test, obs []Observation) string {
	return joined(tt, obs, nil)
}

func joined(tt *testdef.Test, obs []Observation, log protocol.Log) string {
	var got []string
	for _, f := range Evaluate(tt, obs, log) {
		got = append(got, f.Message)
	}
	return strings.Join(got, lineBreak)
}

// expectFailure checks that got holds a failure containing want, or none at all when want is passes.
func expectFailure(t *testing.T, name, got, want string) {
	t.Helper()
	if (want == passes) != (got == passes) || !strings.Contains(got, want) {
		t.Errorf("%s: failures = %q, want %q", name, got, want)
	}
}

func TestSameAs(t *testing.T) {
	dated := func(d string) Observation { return okWith(http.Header{dateField: {d}}) }
	compare := func(step int) *testdef.Test {
		same := &testdef.SameAs{Step: step, Headers: []string{dateField}}
		return &testdef.Test{Steps: []*testdef.Step{{}, {Expect: &testdef.Expect{SameAs: same}}}}
	}
	if got := laterStepMessages(compare(storedStep), []Observation{dated(earlierDate), dated(earlierDate)}); got != passes {
		t.Errorf("an unchanged field failed: %s", got)
	}
	got := laterStepMessages(compare(storedStep), []Observation{dated(earlierDate), dated(laterDate)})
	if !strings.Contains(got, "response field Date is") || !strings.Contains(got, "but step 1 had") {
		t.Errorf("a changed field gave %q", got)
	}
	// a step that was never observed leaves nothing to compare with
	if got := laterStepMessages(compare(missingStep), []Observation{dated(earlierDate), dated(laterDate)}); got != passes {
		t.Errorf("a comparison with an unobserved step failed: %s", got)
	}
}

func TestBodyOf(t *testing.T) {
	tt := &testdef.Test{
		Responses: map[string]*testdef.Response{bigResponse: {BodySize: bigSize}},
		Steps:     []*testdef.Step{{Expect: &testdef.Expect{BodyOf: bigResponse}}},
	}
	whole := protocol.ResponseBody(tt.Responses[bigResponse].Wire())
	if len(whole) != bigSize {
		t.Fatalf("generated body is %d bytes", len(whole))
	}
	damaged := append([]byte{}, whole...)
	damaged[partWay]++
	for name, tc := range map[string]struct {
		body []byte
		want string
	}{
		"the whole body":   {whole, passes},
		"a truncated body": {whole[:partWay], `body is 1000 bytes and differs from the 4096 bytes of response "big" from byte 1000 on`},
		"a damaged body":   {damaged, "from byte 1000 on"},
	} {
		got := laterStepMessages(tt, []Observation{{Status: http.StatusOK, Body: tc.body}})
		expectFailure(t, name, got, tc.want)
	}
}

func TestForwardedContent(t *testing.T) {
	ok := Observation{Status: http.StatusOK}
	arrived := protocol.Log{{
		Step: arrangeStep, Version: http11, Body: sentBody, BodySize: len(sentBody),
		Header:  http.Header{setCookie: {"a=1", "b=2"}},
		Trailer: http.Header{checksum: {headerOne}},
	}}
	body, other := sentBody, "something else"
	runCases(t, []stepCase{
		{"content arrived as sent", &testdef.Expect{ForwardedBody: &body, ForwardedBodySize: new(len(sentBody))}, ok, arrived, passes},
		{"content differs", &testdef.Expect{ForwardedBody: &other}, ok, arrived, `want "something else"`},
		{"content has another length", &testdef.Expect{ForwardedBodySize: new(bigSize)}, ok, arrived, "forwarded content is 10 bytes, want 4096"},
		{"trailer arrived", &testdef.Expect{ForwardedTrailers: []string{checksum + ": 1"}}, ok, arrived, passes},
		{"trailer is missing", &testdef.Expect{ForwardedTrailers: []string{"X-Other"}}, ok, arrived, "forwarded trailer field X-Other is missing"},
		{"version is the one expected", &testdef.Expect{ForwardedVersion: http11}, ok, arrived, passes},
		{"version is another", &testdef.Expect{ForwardedVersion: http10}, ok, arrived, `forwarded HTTP version is "HTTP/1.1"`},
		{"lines arrived separately", &testdef.Expect{ForwardedHeaderLines: cookieLines(twice)}, ok, arrived, passes},
		{"lines were merged", &testdef.Expect{ForwardedHeaderLines: cookieLines(arrangeStep)}, ok, arrived, "forwarded field Set-Cookie arrived on 2 line(s)"},
		{"nothing was forwarded", &testdef.Expect{ForwardedBody: &body}, ok, nil, "never reached the origin, so the content"},
	})
}

func TestMustFail(t *testing.T) {
	cut := Observation{Err: errors.New("unexpected EOF")}
	failing := &testdef.Expect{MustFail: true, ForwardedCount: exactly(arrangeStep)}
	two := protocol.Log{{Step: arrangeStep}, {Step: arrangeStep}}
	runCases(t, []stepCase{
		{"the request fails as it must", failing, cut, two[:arrangeStep], passes},
		{"a failure does not excuse what the origin saw", failing, cut, two, "want exactly 1"},
		{"a complete response arrives instead", failing, Observation{Status: http.StatusOK}, two[:arrangeStep], "a complete response arrived with status 200"},
	})
	// both what arrived and what the origin saw are reported when both are wrong
	got := messages(stepCase{expect: failing, obs: Observation{Status: http.StatusOK}, log: two})
	if strings.Count(got, lineBreak)+firstStep != twoResponses {
		t.Errorf("failures = %q, want two", got)
	}
}

func TestBodyOfAndContentOfEncodedResponse(t *testing.T) {
	zipped := &testdef.Response{BodySize: bigSize, Encoding: protocol.EncodingGzip}
	expecting := func(e *testdef.Expect) *testdef.Test {
		return &testdef.Test{Responses: map[string]*testdef.Response{bigResponse: zipped}, Steps: []*testdef.Step{{Expect: e}}}
	}
	sent, content := expecting(&testdef.Expect{BodyOf: bigResponse}), expecting(&testdef.Expect{ContentOf: bigResponse})
	plain, coded := protocol.ResponseBody(zipped.Wire()), protocol.SentBody(zipped.Wire())
	otherCoded := protocol.SentBody(protocol.Response{Body: sentBody, Encoding: protocol.EncodingGzip})
	labeled := func(coding string) http.Header { return http.Header{contentEncoding: {coding}} }
	for name, tc := range map[string]struct {
		test *testdef.Test
		obs  Observation
		want string
	}{
		"the bytes the origin sent":           {sent, Observation{Header: labeled(protocol.EncodingGzip), Body: coded}, passes},
		"decoded on the way":                  {sent, Observation{Body: plain}, "body is 4096 bytes and differs"},
		"content still encoded":               {content, Observation{Header: labeled("GZIP"), Body: coded}, passes},
		"content decoded on the way":          {content, Observation{Body: plain}, passes},
		"content labeled identity":            {content, Observation{Header: labeled("identity"), Body: plain}, passes},
		"content decoded but still labeled":   {content, Observation{Header: labeled("x-gzip"), Body: plain}, "content cannot be decoded"},
		"content encoded but not labeled":     {content, Observation{Body: coded}, "decoded content is"},
		"content in a coding not asked for":   {content, Observation{Header: labeled("br"), Body: coded}, `content coding "br" is not one`},
		"content that decodes to other bytes": {content, Observation{Header: labeled(protocol.EncodingGzip), Body: otherCoded}, "differs from the 4096 bytes"},
	} {
		tc.obs.Status = http.StatusOK
		expectFailure(t, name, laterStepMessages(tc.test, []Observation{tc.obs}), tc.want)
	}
}

func TestForwardedBodyIntact(t *testing.T) {
	digest := func(b []byte) string {
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:])
	}
	generated := protocol.ResponseBody(protocol.Response{BodySize: bigSize})
	intact := &testdef.Expect{ForwardedBodyIntact: true}
	for name, tc := range map[string]struct {
		step testdef.Step
		got  protocol.LogEntry
		want string
	}{
		"written content arrived":    {testdef.Step{Body: sentBody}, protocol.LogEntry{BodySize: len(sentBody), BodySHA256: digest([]byte(sentBody))}, passes},
		"generated content arrived":  {testdef.Step{BodySize: bigSize}, protocol.LogEntry{BodySize: bigSize, BodySHA256: digest(generated)}, passes},
		"no content sent or arrived": {testdef.Step{}, protocol.LogEntry{}, passes},
		"part of it arrived":         {testdef.Step{BodySize: bigSize}, protocol.LogEntry{BodySize: partWay}, "the origin received 1000 bytes of content, but 4096 were sent"},
		"other bytes arrived":        {testdef.Step{Body: sentBody}, protocol.LogEntry{BodySize: len(sentBody), BodySHA256: digest(generated)}, "but not the same bytes"},
	} {
		tc.step.Expect, tc.got.Step = intact, arrangeStep
		tt := &testdef.Test{Steps: []*testdef.Step{&tc.step}}
		expectFailure(t, name, joined(tt, []Observation{{Status: http.StatusOK}}, protocol.Log{tc.got}), tc.want)
	}
}

const (
	rangedResponse = "ranged"
	boundary       = "MECONE"
	twoParts       = "--MECONE\r\nContent-Range: bytes 0-4/36\r\n\r\n01234\r\n--MECONE\r\nContent-Range: bytes 10-14/*\r\n\r\nabcde\r\n--MECONE--\r\n"
	onePart        = "--MECONE\r\nContent-Range: bytes 0-4/36\r\n\r\n01234\r\n--MECONE--\r\n"
	wrongBytes     = "--MECONE\r\nContent-Range: bytes 0-4/36\r\n\r\n56789\r\n--MECONE--\r\n"
	noRange        = "--MECONE\r\nContent-Type: text/plain\r\n\r\n01234\r\n--MECONE--\r\n"
	pastTheEnd     = "--MECONE\r\nContent-Range: bytes 30-40/36\r\n\r\n0123456789a\r\n--MECONE--\r\n"
	backwards      = "--MECONE\r\nContent-Range: bytes 9-4/36\r\n\r\n\r\n--MECONE--\r\n"
	wrongLength    = "--MECONE\r\nContent-Range: bytes 0-4/99\r\n\r\n01234\r\n--MECONE--\r\n"
	hugeOffset     = "--MECONE\r\nContent-Range: bytes 0-99999999999999999999999/36\r\n\r\n01234\r\n--MECONE--\r\n"
	unfinished     = "--MECONE\r\nContent-Range: bytes 0-4/36\r\n\r\n012"
	badPartHeader  = "--MECONE\r\nnot a header line\r\n\r\n01234\r\n--MECONE--\r\n"
	notParts       = "no boundary anywhere in here"
	rangedSize     = 36
	outOfRange     = "is not within the 36 bytes"
)

func TestBodyParts(t *testing.T) {
	parts := func(count *testdef.Count) *testdef.Test {
		return &testdef.Test{
			Responses: map[string]*testdef.Response{rangedResponse: {BodySize: rangedSize}},
			Steps:     []*testdef.Step{{Expect: &testdef.Expect{BodyPartsOf: rangedResponse, BodyParts: count}}},
		}
	}
	multipart := http.Header{contentType: {byteranges + "; boundary=" + boundary}}
	for name, tc := range map[string]struct {
		test   *testdef.Test
		header http.Header
		body   string
		want   string
	}{
		"each part is the range it claims":  {parts(exactly(twice)), multipart, twoParts, passes},
		"the parts are not counted":         {parts(nil), multipart, twoParts, passes},
		"fewer parts than expected":         {parts(exactly(twice)), multipart, onePart, "the multipart body has parts 1 time(s)"},
		"a part holds other bytes":          {parts(nil), multipart, wrongBytes, "part 1: holds"},
		"a part names no range":             {parts(nil), multipart, noRange, "which is not a byte range"},
		"a range past the end":              {parts(nil), multipart, pastTheEnd, outOfRange},
		"a range that runs backwards":       {parts(nil), multipart, backwards, outOfRange},
		"a range too large to count":        {parts(nil), multipart, hugeOffset, outOfRange},
		"another complete length":           {parts(nil), multipart, wrongLength, "gives a complete length other than 36"},
		"a part that ends early":            {parts(nil), multipart, unfinished, "cannot be read"},
		"a part with a malformed header":    {parts(nil), multipart, badPartHeader, "multipart body cannot be read"},
		"a body with no parts at all":       {parts(nil), multipart, notParts, "the multipart body holds no parts"},
		"a response that is not multipart":  {parts(nil), http.Header{contentType: {"text/plain"}}, twoParts, "response is not multipart/byteranges"},
		"a response with no content type":   {parts(nil), nil, twoParts, "response is not multipart/byteranges"},
		"a multipart of some other subtype": {parts(nil), http.Header{contentType: {"multipart/mixed; boundary=" + boundary}}, twoParts, "not multipart/byteranges"},
	} {
		got := laterStepMessages(tc.test, []Observation{{Status: http.StatusOK, Header: tc.header, Body: []byte(tc.body)}})
		expectFailure(t, name, got, tc.want)
	}
}

func TestAnyStep(t *testing.T) {
	collapsed := &testdef.Expect{Headers: []string{"Cache-Status: ~collapsed"}}
	tt := &testdef.Test{
		Steps:   []*testdef.Step{{}, {}, {}},
		AnyStep: []*testdef.AnyStep{{Steps: []int{twice, twice + firstStep}, Expect: collapsed}},
	}
	status := func(v string) Observation { return okWith(http.Header{"Cache-Status": {v}}) }
	plain, joined := status("mecone; fwd=miss"), status("mecone; fwd=miss; collapsed")
	for name, tc := range map[string]struct {
		obs  []Observation
		want string
	}{
		"one of the steps shows it":     {[]Observation{plain, plain, joined}, passes},
		"an earlier step shows it":      {[]Observation{plain, joined, plain}, passes},
		"only an unlisted step does":    {[]Observation{joined, plain, plain}, "none of these steps met the expectation: (step 2)"},
		"a failed request is not it":    {[]Observation{plain, {Err: errors.New("reset")}, plain}, "(step 2) request failed: reset; (step 3)"},
		"a step that was never reached": {[]Observation{plain, plain}, passes},
	} {
		fails := Evaluate(tt, tc.obs, nil)
		var got []string
		for _, f := range fails {
			got = append(got, f.Message)
		}
		expectFailure(t, name, strings.Join(got, lineBreak), tc.want)
		if len(fails) > none && fails[first].Step != twice {
			t.Errorf("%s: reported against step %d, want the first listed step", name, fails[first].Step)
		}
	}
}

func TestRawExpectations(t *testing.T) {
	ok := func(body string) Observation { return Observation{Status: http.StatusOK, Body: []byte(body)} }
	a, b := "first", "second"
	clean := ok(a)
	clean.Replies = []Observation{ok(a), ok(b)}
	messy := clean
	messy.Violations, messy.Extra = []string{"a line ends with a bare LF"}, twice
	both := &testdef.Expect{Replies: []*testdef.Expect{{Body: &a}, {Body: &b}}}
	continued := Observation{Status: http.StatusOK, Interim: []int{http.StatusContinue}}
	runCases(t, []stepCase{
		{"well formed, as asked", &testdef.Expect{WellFormed: true}, clean, nil, passes},
		{"malformed, and asked", &testdef.Expect{WellFormed: true}, messy, nil, "is not well formed: a line ends with a bare LF"},
		{"surplus bytes, and asked", &testdef.Expect{WellFormed: true}, messy, nil, "2 bytes arrived after the last reply"},
		{"malformed, not asked", &testdef.Expect{}, messy, nil, passes},
		{"each reply as expected", both, clean, nil, passes},
		{"a reply that differs", &testdef.Expect{Replies: []*testdef.Expect{{Body: &a}, {Body: &a}}}, clean, nil, `reply 2: body is "second"`},
		{"fewer replies than expected", both, ok(a), nil, "the connection carried 0 replies, want 2"},
		{"no interim response, as required", &testdef.Expect{NoInterim: true}, clean, nil, passes},
		{"an interim response where none may be", &testdef.Expect{NoInterim: true}, continued, nil, "interim responses [100] came before"},
	})
}

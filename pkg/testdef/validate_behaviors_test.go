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

package testdef

import (
	"net/http"
	"testing"
	"time"

	"github.com/trickstercache/mecone/pkg/proto"

	"go.yaml.in/yaml/v3"
)

const (
	shortBody    = "0123456789"
	pieceBytes   = 4
	cutAt        = 5
	pieceGap     = Duration(10 * time.Millisecond)
	halfSecond   = Duration(500 * time.Millisecond)
	rawMessage   = "HTTP/1.0 200 OK\r\n\r\nhello"
	cookieField  = "Set-Cookie"
	dateField    = "Date"
	versionOne   = "HTTP/1.1"
	rawRequest   = "GET ${test_path} HTTP/1.1\r\nHost: ${host}\r\nMecone-Step: ${step}\r\n\r\n"
	twoLines     = 2
	secondStep   = 2
	thirdStep    = 3
	behavingYAML = `
id: behaving
title: Every way a response and a request can be shaped
level: should
responses:
  stored:
    headers: ["Cache-Control: max-age=60", "Location: ${test_path}/member", "Last-Modified: ${now-1h|rfc850}"]
    body_size: 4096
    omit_date: true
    encoding: gzip
    chunk_size: 512
    chunk_delay: 10ms
  cut:
    body: "0123456789"
    truncate_after: 5
  odd:
    raw: "HTTP/1.0 200 OK\r\nX-Long: ${repeat:64:a}\r\n\r\nhello"
steps:
  - method: POST
    body_size: 2048
    chunked: true
    trailers: ["X-Sum: abc"]
    respond_with: stored
    expect:
      header_lines: {Set-Cookie: 2}
      body_size: 4096
      body_of: stored
      http_version: "~^HTTP/1"
      connection_close: false
      elapsed: {max: 500ms}
      forwarded_body_size: 2048
      forwarded_trailers: ["X-Sum: abc"]
      forwarded_version: HTTP/1.1
      forwarded_header_lines: {X-Sum: {max: 1}}
  - respond_with: stored
    expect:
      same_as: {step: 1, headers: [Date]}
  - respond_with: cut
    expect:
      must_fail: true
  - method: POST
    body: sent
    respond_with: odd
    expect:
      forwarded_body: sent
`
)

func TestBehaviorsDecodeAndValidate(t *testing.T) {
	var tt Test
	if err := yaml.Unmarshal([]byte(behavingYAML), &tt); err != nil {
		t.Fatal(err)
	}
	if err := tt.Validate(); err != nil {
		t.Fatalf("a valid use of every behavior was rejected: %v", err)
	}
	if !tt.Disruptive() {
		t.Error("a test whose origin cuts a response short must run alone")
	}
	wire := tt.Responses["stored"].Wire()
	if !wire.OmitDate || wire.Encoding != encodingGzip || wire.ChunkSize == none || wire.ChunkDelayMS != time.Duration(pieceGap).Milliseconds() {
		t.Errorf("wire response = %+v", wire)
	}
	if cut := tt.Responses["cut"].Wire(); cut.TruncateAfter != cutAt || tt.Responses["odd"].Wire().Raw == unset {
		t.Errorf("wire truncation = %+v", cut)
	}
}

func rawTest(mutate func(*Test)) *Test {
	x := validTest()
	x.Protocols = []proto.Proto{proto.H1}
	x.Steps = []*Step{{Raw: RawRequests{rawRequest}}}
	mutate(x)
	return x
}

func TestRawRequestsYAML(t *testing.T) {
	var decoded struct {
		One  RawRequests `yaml:"one"`
		Many RawRequests `yaml:"many"`
	}
	if err := yaml.Unmarshal([]byte("one: a\nmany: [a, b]\n"), &decoded); err != nil || len(decoded.One) != onlyOne || len(decoded.Many) != twoLines {
		t.Fatalf("decoded %+v, %v", decoded, err)
	}
	assertRejected(t, &decoded.One, "{a: 1}")
}

func TestRawSteps(t *testing.T) {
	replies := &Expect{WellFormed: true, Replies: []*Expect{{Status: StatusSet{http.StatusOK}}, {Body: new(shortBody)}}}
	ok := rawTest(func(x *Test) { x.Steps[none].Expect = replies })
	if err := ok.Validate(); err != nil || !ok.Steps[none].IsRaw() {
		t.Errorf("a valid raw step was rejected: %v", err)
	}
	for name, mutate := range invalidRawSteps {
		if rawTest(mutate).Validate() == nil {
			t.Errorf("%s: expected a validation error", name)
		}
	}
}

var invalidRawSteps = map[string]func(*Test){
	"raw beside a method":       func(x *Test) { x.Steps[none].Method = http.MethodGet },
	"raw beside content":        func(x *Test) { x.Steps[none].Body = shortBody },
	"raw over another protocol": func(x *Test) { x.Steps[none].Over = proto.H2 },
	"raw over every protocol":   func(x *Test) { x.Protocols = nil },
	"raw over h2":               func(x *Test) { x.Protocols = []proto.Proto{proto.H2} },
	"an empty raw request":      func(x *Test) { x.Steps[none].Raw = RawRequests{unset} },
	"a bad pause":               func(x *Test) { x.Steps[none].Raw = RawRequests{"GET / HTTP/1.1${pause:soon}"} },
	"a bad template":            func(x *Test) { x.Steps[none].Raw = RawRequests{"GET ${nowhere} HTTP/1.1"} },
	"a nil reply":               func(x *Test) { x.Steps[none].Expect = &Expect{Replies: []*Expect{nil}} },
	"a reply with replies":      func(x *Test) { x.Steps[none].Expect = &Expect{Replies: []*Expect{{Replies: []*Expect{{}}}}} },
	"a reply about the origin":  func(x *Test) { x.Steps[none].Expect = &Expect{Replies: []*Expect{{Forwarded: new(true)}}} },
	"a reply that may fail":     func(x *Test) { x.Steps[none].Expect = &Expect{Replies: []*Expect{{MayFail: true}}} },
	"an invalid reply": func(x *Test) {
		x.Steps[none].Expect = &Expect{Replies: []*Expect{{Status: StatusSet{maxStatus + firstStep}}}}
	},
	"must_fail with replies": func(x *Test) { x.Steps[none].Expect = &Expect{MustFail: true, Replies: []*Expect{{}}} },
}

func TestRawExpectationsNeedARawStep(t *testing.T) {
	for name, e := range map[string]*Expect{"well_formed": {WellFormed: true}, "replies": {Replies: []*Expect{{}}}} {
		x := validTest()
		withExpect(e)(x)
		if x.Validate() == nil {
			t.Errorf("%s on a step that is not raw was accepted", name)
		}
	}
}

func TestNeedsHTTP1Origin(t *testing.T) {
	raw := &Test{Responses: map[string]*Response{onlyResponse: {Raw: rawMessage}, firstResponse: nil}}
	if !raw.NeedsHTTP1Origin() || (&Test{Responses: map[string]*Response{onlyResponse: {Body: shortBody}}}).NeedsHTTP1Origin() {
		t.Error("only a test with a raw response needs an HTTP/1.x origin connection")
	}
}

func TestDisruptive(t *testing.T) {
	for name, tc := range map[string]struct {
		test *Test
		want bool
	}{
		"an ordinary test":      {&Test{Responses: map[string]*Response{onlyResponse: {Body: shortBody}}}, false},
		"a test that says so":   {&Test{Isolated: true}, true},
		"a dropped connection":  {&Test{Responses: map[string]*Response{onlyResponse: {Disconnect: true}}}, true},
		"a truncated response":  {&Test{Responses: map[string]*Response{onlyResponse: {Body: shortBody, TruncateAfter: cutAt}}}, true},
		"a raw response":        {&Test{Responses: map[string]*Response{onlyResponse: {Raw: rawMessage}}}, true},
		"a missing response":    {&Test{Responses: map[string]*Response{onlyResponse: nil}}, false},
		"pieces are not a risk": {&Test{Responses: map[string]*Response{onlyResponse: {Body: shortBody, ChunkSize: pieceBytes}}}, false},
	} {
		if got := tc.test.Disruptive(); got != tc.want {
			t.Errorf("%s: Disruptive() = %v, want %v", name, got, tc.want)
		}
	}
}

func withSteps(steps ...*Step) func(*Test) {
	return func(x *Test) { x.Steps = steps }
}

var invalidBehaviors = map[string]func(*Test){
	"unknown encoding":          withResponse(&Response{Body: shortBody, Encoding: "br"}),
	"negative chunk size":       withResponse(&Response{Body: shortBody, ChunkSize: -pieceBytes}),
	"negative chunk delay":      withResponse(&Response{Body: shortBody, ChunkSize: pieceBytes, ChunkDelay: -pieceGap}),
	"chunk delay without size":  withResponse(&Response{Body: shortBody, ChunkDelay: pieceGap}),
	"negative truncation":       withResponse(&Response{Body: shortBody, TruncateAfter: -cutAt}),
	"truncation of an encoded":  withResponse(&Response{Body: shortBody, TruncateAfter: cutAt, Encoding: encodingGzip}),
	"truncation past the end":   withResponse(&Response{Body: shortBody, TruncateAfter: len(shortBody)}),
	"raw beside a status":       withResponse(&Response{Raw: rawMessage, Status: http.StatusOK}),
	"raw beside headers":        withResponse(&Response{Raw: rawMessage, Headers: []string{"X-A: 1"}}),
	"raw beside omit_date":      withResponse(&Response{Raw: rawMessage, OmitDate: true}),
	"raw with a bad template":   withResponse(&Response{Raw: "HTTP/1.1 200 OK\r\nDate: ${then}\r\n\r\n"}),
	"raw with a bad pause":      withResponse(&Response{Raw: "HTTP/1.1 200 OK\r\n${pause:soon}\r\n"}),
	"raw with an endless pause": withResponse(&Response{Raw: "HTTP/1.1 200 OK\r\n${pause:1h}\r\n"}),
	"request body and size":     withStep(func(s *Step) { s.Body, s.BodySize = shortBody, cutAt }),
	"negative request size":     withStep(func(s *Step) { s.BodySize = -cutAt }),
	"oversized request":         withStep(func(s *Step) { s.BodySize = maxBodySize + cutAt }),
	"trailers without chunks":   withStep(func(s *Step) { s.Body, s.Trailers = shortBody, []string{"X-Sum: 1"} }),
	"bad request trailer":       withStep(func(s *Step) { s.Chunked, s.Trailers = true, []string{"X-Sum"} }),
	"bad line count name":       withExpect(&Expect{HeaderLines: map[string]Count{"Set Cookie": {Min: new(twoLines)}}}),
	"inverted line count":       withExpect(&Expect{ForwardedHeaderLines: map[string]Count{cookieField: {Min: new(twoLines), Max: new(onlyOne)}}}),
	"negative body size":        withExpect(&Expect{BodySize: new(-cutAt)}),
	"negative forwarded size":   withExpect(&Expect{ForwardedBodySize: new(-cutAt)}),
	"bad version pattern":       withExpect(&Expect{HTTPVersion: "~["}),
	"bad forwarded version":     withExpect(&Expect{ForwardedVersion: "!~["}),
	"bad forwarded trailer":     withExpect(&Expect{ForwardedTrailers: []string{": x"}}),
	"negative elapsed":          withExpect(&Expect{Elapsed: &Elapsed{Max: -halfSecond}}),
	"empty elapsed":             withExpect(&Expect{Elapsed: &Elapsed{}}),
	"inverted elapsed":          withExpect(&Expect{Elapsed: &Elapsed{Min: halfSecond, Max: pieceGap}}),
	"same_as without headers":   withSteps(&Step{}, &Step{Expect: &Expect{SameAs: &SameAs{Step: firstStep}}}),
	"same_as with a value":      withSteps(&Step{}, &Step{Expect: &Expect{SameAs: &SameAs{Step: firstStep, Headers: []string{"Date: x"}}}}),
	"same_as with itself":       withSteps(&Step{}, &Step{Expect: &Expect{SameAs: &SameAs{Step: secondStep, Headers: []string{dateField}}}}),
	"same_as with step zero":    withSteps(&Step{}, &Step{Expect: &Expect{SameAs: &SameAs{Headers: []string{dateField}}}}),
	"same_as with a wait": withSteps(
		&Step{Wait: new(halfSecond)},
		&Step{Expect: &Expect{SameAs: &SameAs{Step: firstStep, Headers: []string{dateField}}}},
	),
	"same_as in an alternative": withExpect(&Expect{AnyOf: []*Expect{{SameAs: &SameAs{Step: firstStep, Headers: []string{dateField}}}}}),
	"unknown body_of":           withExpect(&Expect{BodyOf: unknownName}),
	"unknown content_of":        withExpect(&Expect{ContentOf: unknownName}),
	"unforwarded intact body":   withExpect(&Expect{Forwarded: new(false), ForwardedBodyIntact: true}),
	"unknown body_parts_of":     withExpect(&Expect{BodyPartsOf: unknownName}),
	"parts of nothing":          withExpect(&Expect{BodyParts: &Count{Min: new(twoLines)}}),
	"must_fail with parts": func(x *Test) {
		withResponse(&Response{Body: shortBody})(x)
		withExpect(&Expect{MustFail: true, BodyPartsOf: onlyResponse})(x)
	},
	"negative parts": func(x *Test) {
		withResponse(&Response{Body: shortBody})(x)
		withExpect(&Expect{BodyPartsOf: onlyResponse, BodyParts: &Count{Max: new(-twoLines)}})(x)
	},
	"interim both wanted and not": withExpect(&Expect{NoInterim: true, Interim: []int{http.StatusContinue}}),
	"must_fail with no_interim":   withExpect(&Expect{MustFail: true, NoInterim: true}),
	"unknown protocol on a step":  withStep(func(s *Step) { s.Over = "h9" }),
	"bad template in a path":      withStep(func(s *Step) { s.Path = "/${then}" }),
	"bad template in a query":     withStep(func(s *Step) { s.Query = "q=${repeat:x:a}" }),
	"must and may fail":           withExpect(&Expect{MustFail: true, MayFail: true}),
	"must_fail with a status":     withExpect(&Expect{MustFail: true, Status: StatusSet{http.StatusOK}}),
	"must_fail with a version":    withExpect(&Expect{MustFail: true, HTTPVersion: versionOne}),
	"unforwarded content":         withExpect(&Expect{Forwarded: new(false), ForwardedBody: new(shortBody)}),
	"unforwarded version":         withExpect(&Expect{Forwarded: new(false), ForwardedVersion: versionOne}),
}

func withAnyStep(group *AnyStep) func(*Test) {
	return func(x *Test) {
		x.Steps = []*Step{{}, {Wait: new(halfSecond)}, {}}
		x.AnyStep = []*AnyStep{group}
	}
}

var invalidAnyStep = map[string]func(*Test){
	"nil group":              withAnyStep(nil),
	"no expectation":         withAnyStep(&AnyStep{Steps: []int{firstStep, thirdStep}}),
	"one step":               withAnyStep(&AnyStep{Steps: []int{firstStep}, Expect: &Expect{}}),
	"a wait step":            withAnyStep(&AnyStep{Steps: []int{firstStep, secondStep}, Expect: &Expect{}}),
	"a step past the end":    withAnyStep(&AnyStep{Steps: []int{firstStep, thirdStep + firstStep}, Expect: &Expect{}}),
	"step zero":              withAnyStep(&AnyStep{Steps: []int{none, thirdStep}, Expect: &Expect{}}),
	"a failure expectation":  withAnyStep(&AnyStep{Steps: []int{firstStep, thirdStep}, Expect: &Expect{MayFail: true}}),
	"an invalid expectation": withAnyStep(&AnyStep{Steps: []int{firstStep, thirdStep}, Expect: &Expect{Status: StatusSet{maxStatus + firstStep}}}),
	"an unknown response":    withAnyStep(&AnyStep{Steps: []int{firstStep, thirdStep}, Expect: &Expect{BodyOf: unknownName}}),
}

func TestValidateAnyStep(t *testing.T) {
	ok := validTest()
	withAnyStep(&AnyStep{Steps: []int{firstStep, thirdStep}, Expect: &Expect{Headers: []string{cookieField}}})(ok)
	if err := ok.Validate(); err != nil {
		t.Errorf("a valid any_step was rejected: %v", err)
	}
	for name, mutate := range invalidAnyStep {
		x := validTest()
		mutate(x)
		if x.Validate() == nil {
			t.Errorf("%s: expected a validation error", name)
		}
	}
}

func TestValidateBehaviorErrors(t *testing.T) {
	for name, mutate := range invalidBehaviors {
		t.Run(name, func(t *testing.T) {
			x := validTest()
			mutate(x)
			if x.Validate() == nil {
				t.Error("expected a validation error")
			}
		})
	}
}

func TestBehaviorsThatAreValid(t *testing.T) {
	for name, mutate := range map[string]func(*Test){
		"raw with a delay":             withResponse(&Response{Raw: rawMessage, Delay: pieceGap}),
		"truncation short of the end":  withResponse(&Response{BodySize: sampleBodySize, TruncateAfter: cutAt}),
		"a step over another protocol": withStep(func(s *Step) { s.Over = proto.H2 }),
		"a long path and query":        withStep(func(s *Step) { s.Path, s.Query = "/${repeat:2000:a}", "q=${repeat:2000:b}" }),
		"counted parts of a response": func(x *Test) {
			withResponse(&Response{Body: shortBody})(x)
			withExpect(&Expect{BodyPartsOf: onlyResponse, BodyParts: &Count{Min: new(twoLines)}})(x)
		},
		"a lower bound on elapsed":     withExpect(&Expect{Elapsed: &Elapsed{Min: halfSecond}}),
		"must_fail with origin checks": withExpect(&Expect{MustFail: true, Forwarded: new(true), ForwardedCount: &Count{Max: new(onlyOne)}}),
	} {
		x := validTest()
		mutate(x)
		if err := x.Validate(); err != nil {
			t.Errorf("%s was rejected: %v", name, err)
		}
	}
}

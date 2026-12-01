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
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/trickstercache/mecone/pkg/protocol"
	"github.com/trickstercache/mecone/pkg/testdef"
)

const (
	testID      = "0123456789abcdef0123456789abcdef"
	sentTarget  = "/a%2Fb//c?x=1"
	otherTarget = "/a/b/c?x=1"
	etag        = "Etag"
	strongTag   = `"v1"`
	passes      = ""
	twice       = 2
)

func targetOf(rel string) string {
	return protocol.TestPrefix + testID + rel
}

func exactly(n int) *testdef.Count {
	return &testdef.Count{Min: &n, Max: &n}
}

func atMost(n int) *testdef.Count {
	return &testdef.Count{Max: &n}
}

type stepCase struct {
	name   string
	expect *testdef.Expect
	obs    Observation
	log    protocol.Log
	// want is a fragment of the one failure expected, or passes when none is
	want string
}

func runCases(t *testing.T, cases []stepCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := messages(tc)
			if (tc.want == passes) != (got == passes) || !strings.Contains(got, tc.want) {
				t.Errorf("failures = %q, want one containing %q", got, tc.want)
			}
		})
	}
}

// messages evaluates a case's one step and joins whatever failures it produced.
func messages(tc stepCase) string {
	tt := &testdef.Test{Steps: []*testdef.Step{{Expect: tc.expect}}}
	var got []string
	for _, f := range Evaluate(tt, []Observation{tc.obs}, tc.log) {
		got = append(got, f.Message)
	}
	return strings.Join(got, lineBreak)
}

func forwardedOnce(method, rel string) protocol.Log {
	return protocol.Log{{Step: arrangeStep, Method: method, Target: targetOf(rel)}}
}

func TestForwardedRequest(t *testing.T) {
	ok := Observation{Status: http.StatusOK}
	headOrGet := &testdef.Expect{ForwardedMethod: testdef.Methods{http.MethodHead, http.MethodGet}}
	headOnly := &testdef.Expect{ForwardedMethod: testdef.Methods{http.MethodHead}}
	putTo := &testdef.Expect{ForwardedMethod: testdef.Methods{http.MethodPut}, ForwardedTarget: sentTarget}
	runCases(t, []stepCase{
		{"method is one of those allowed", headOrGet, ok, forwardedOnce(http.MethodGet, sentTarget), passes},
		{"method is not allowed", headOnly, ok, forwardedOnce(http.MethodGet, sentTarget), "forwarded method is GET, want HEAD"},
		{"target arrived as sent", &testdef.Expect{ForwardedTarget: sentTarget}, ok, forwardedOnce(http.MethodGet, sentTarget), passes},
		{"target was rewritten", &testdef.Expect{ForwardedTarget: sentTarget}, ok, forwardedOnce(http.MethodGet, otherTarget), `forwarded target is "/a/b/c?x=1"`},
		{"target matches a pattern", &testdef.Expect{ForwardedTarget: `~^/a%2Fb`}, ok, forwardedOnce(http.MethodGet, sentTarget), passes},
		{"target must not be this", &testdef.Expect{ForwardedTarget: "!" + otherTarget}, ok, forwardedOnce(http.MethodGet, otherTarget), "which it must not be"},
		{"target with nothing after the test's URL", &testdef.Expect{ForwardedTarget: "~^$"}, ok, forwardedOnce(http.MethodGet, passes), passes},
		{"target with only a query", &testdef.Expect{ForwardedTarget: "?x=1"}, ok, forwardedOnce(http.MethodGet, "?x=1"), passes},
		{"both wrong", putTo, ok, forwardedOnce(http.MethodGet, otherTarget), "forwarded method is GET, want PUT"},
		{"never forwarded", headOrGet, ok, nil, "never reached the origin"},
	})
}

func TestRelativeTarget(t *testing.T) {
	for target, want := range map[string]string{
		targetOf("/x?y=1"):               "/x?y=1",
		targetOf(passes):                 passes,
		"http://origin" + targetOf("/x"): "/x",
		"/elsewhere":                     "/elsewhere",
	} {
		if got := relativeTarget(target); got != want {
			t.Errorf("relativeTarget(%q) = %q, want %q", target, got, want)
		}
	}
}

func TestCounts(t *testing.T) {
	ok := Observation{Status: http.StatusOK}
	two := protocol.Log{{Step: arrangeStep}, {Step: arrangeStep}}
	stray := protocol.Log{{Step: arrangeStep}, {Step: noStep}}
	runCases(t, []stepCase{
		{"forwarded exactly once", &testdef.Expect{ForwardedCount: exactly(arrangeStep)}, ok, two[:arrangeStep], passes},
		{"forwarded twice, not once", &testdef.Expect{ForwardedCount: exactly(arrangeStep)}, ok, two, "the origin received this request 2 time(s), want exactly 1"},
		{"forwarded within a bound", &testdef.Expect{ForwardedCount: atMost(twice)}, ok, two, passes},
		{"nothing arrived unasked", &testdef.Expect{UnsolicitedCount: exactly(none)}, ok, two, passes},
		{"something arrived unasked", &testdef.Expect{UnsolicitedCount: exactly(none)}, ok, stray, "requests no step sent 1 time(s), want exactly 0"},
	})
}

func TestAnyOf(t *testing.T) {
	alternatives := &testdef.Expect{
		HeadersAbsent: []string{via},
		AnyOf: []*testdef.Expect{
			{Status: testdef.StatusSet{http.StatusRequestedRangeNotSatisfiable}, Headers: []string{"Content-Range"}},
			{Status: testdef.StatusSet{http.StatusOK}},
		},
	}
	withRange := Observation{Status: http.StatusRequestedRangeNotSatisfiable, Header: http.Header{"Content-Range": {"bytes */20"}}}
	runCases(t, []stepCase{
		{"the first alternative holds", alternatives, withRange, nil, passes},
		{"the second alternative holds", alternatives, Observation{Status: http.StatusOK}, nil, passes},
		{
			"neither holds", alternatives,
			Observation{Status: http.StatusPartialContent},
			nil,
			"none of the alternatives held: (1) status is 206, want 416, response field Content-Range is missing; (2) status is 206, want 200",
		},
		{"an alternative holds but the rest does not", alternatives, Observation{Status: http.StatusOK, Header: http.Header{via: {"1.1 p"}}}, nil, "must be absent"},
	})
}

func TestNegatedLines(t *testing.T) {
	withTag := func(tag string) Observation {
		return Observation{Status: http.StatusOK, Header: http.Header{etag: {tag}}}
	}
	notThisTag := &testdef.Expect{Headers: []string{etag + ": !" + strongTag}}
	notWeak := &testdef.Expect{Headers: []string{etag + `: !~^W/`}}
	runCases(t, []stepCase{
		{"the value differs", notThisTag, withTag(`"v2"`), nil, passes},
		{"the value is the one ruled out", notThisTag, withTag(strongTag), nil, `Etag is "\"v1\"", which it must not be`},
		{"the field is absent", notThisTag, Observation{Status: http.StatusOK}, nil, passes},
		{"the value does not match the pattern", notWeak, withTag(strongTag), nil, passes},
		{"the value matches the pattern ruled out", notWeak, withTag("W/" + strongTag), nil, "which it must not be"},
	})
}

func TestMayFail(t *testing.T) {
	reset := Observation{Err: errors.New("connection reset by peer")}
	once := &testdef.Expect{MayFail: true, Status: testdef.StatusSet{http.StatusBadGateway}, ForwardedCount: exactly(arrangeStep)}
	two := protocol.Log{{Step: arrangeStep}, {Step: arrangeStep}}
	runCases(t, []stepCase{
		{"a failed request is accepted and the origin's side still checked", once, reset, two[:arrangeStep], passes},
		{"a failed request does not excuse what the origin saw", once, reset, two, "want exactly 1"},
		{"a response is still checked when one arrives", once, Observation{Status: http.StatusOK}, two[:arrangeStep], "status is 200, want 502"},
		{"without may_fail a failed request fails the step", &testdef.Expect{}, reset, nil, "request failed: connection reset by peer"},
	})
}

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

package protocol

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	empty         = ""
	plainText     = "plain"
	explicitBody  = "abc"
	generatedBody = "0123456789abcdefghijklmnopqrstuvwxyz01"
	pathID        = "x"
	sentBodySize  = 4096
	stepThree     = 3
	shortStall    = 250 * time.Millisecond
)

var testNow = time.Date(2026, 9, 11, 12, 0, 0, 0, time.UTC)

var testScript = Script{
	Responses: map[string]Response{"a": {Status: http.StatusCreated}, "b": {Status: http.StatusAccepted}},
	Steps:     map[int]string{1: "a", 3: "b"},
	Default:   "b",
}

var responseForCases = map[int]string{0: "b", 1: "a", 2: "b", 3: "b"}

func TestSplitLine(t *testing.T) {
	cases := []struct {
		in, name, value string
		has             bool
	}{
		{"Cache-Control: max-age=60", "Cache-Control", "max-age=60", true},
		{"Via", "Via", empty, false},
		{"X-Empty:", "X-Empty", empty, true},
		{" Name :  spaced value \t", "Name", "spaced value", true},
		{"Link: <a:b>; rel=x", "Link", "<a:b>; rel=x", true},
	}
	for _, c := range cases {
		name, value, has := SplitLine(c.in)
		if name != c.name || value != c.value || has != c.has {
			t.Errorf("SplitLine(%q) = %q, %q, %v", c.in, name, value, has)
		}
	}
}

func TestExpand(t *testing.T) {
	cases := map[string]string{
		plainText:        plainText,
		"${now}":         "Fri, 11 Sep 2026 12:00:00 GMT",
		"${now+1h}":      "Fri, 11 Sep 2026 13:00:00 GMT",
		"a ${now-90s} b": "a Fri, 11 Sep 2026 11:58:30 GMT b",
		"${nope}":        "${nope}",
	}
	for in, want := range cases {
		if got := Expand(in, testNow); got != want {
			t.Errorf("Expand(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckTemplates(t *testing.T) {
	for _, ok := range []string{empty, plainText, "${now}", "x ${now+1h} y ${now-2m30s}"} {
		if err := CheckTemplates(ok); err != nil {
			t.Errorf("CheckTemplates(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"${now", "${later}", "${now*5}", "${now+5x}"} {
		if CheckTemplates(bad) == nil {
			t.Errorf("CheckTemplates(%q) succeeded", bad)
		}
	}
}

func TestResponseBody(t *testing.T) {
	cases := []struct {
		r    Response
		want string
	}{
		{Response{Body: explicitBody, BodySize: len(generatedBody)}, explicitBody},
		{Response{BodySize: len(generatedBody)}, generatedBody},
		{Response{}, empty},
	}
	for _, c := range cases {
		if got := string(ResponseBody(c.r)); got != c.want {
			t.Errorf("ResponseBody(%+v) = %q, want %q", c.r, got, c.want)
		}
	}
}

func TestScriptResponseFor(t *testing.T) {
	for step, want := range responseForCases {
		name, r := testScript.ResponseFor(step)
		if name != want || !reflect.DeepEqual(r, testScript.Responses[want]) {
			t.Errorf("ResponseFor(%d) = %q, %+v, want %q", step, name, r, want)
		}
	}
}

func TestEmptyScriptResponseFor(t *testing.T) {
	var none Script
	for step := range responseForCases {
		if name, r := none.ResponseFor(step); name != empty || !reflect.DeepEqual(r, Response{}) {
			t.Errorf("ResponseFor(%d) = %q, %+v", step, name, r)
		}
	}
}

func TestNewID(t *testing.T) {
	id := NewID()
	if !ValidID(id) {
		t.Fatalf("NewID() = %q is not valid", id)
	}
	if NewID() == id {
		t.Error("NewID returned the same ID twice")
	}
}

func TestValidID(t *testing.T) {
	for _, bad := range []string{empty, "abc123", strings.Repeat("g", idLen), strings.Repeat("A", idLen)} {
		if ValidID(bad) {
			t.Errorf("ValidID(%q) = true", bad)
		}
	}
}

func TestTestPath(t *testing.T) {
	cases := []struct{ file, want string }{
		{empty, "/t/x"},
		{"/a/b", "/t/x/a/b"},
		{"a", "/t/x/a"},
	}
	for _, c := range cases {
		if got := TestPath(pathID, c.file); got != c.want {
			t.Errorf("TestPath(%q, %q) = %q, want %q", pathID, c.file, got, c.want)
		}
	}
}

func TestExpandIn(t *testing.T) {
	scope := Scope{Now: testNow, TestPath: "/t/abc", Host: "proxy.test:8080", Step: stepThree}
	cases := map[string]string{
		"${now|rfc850}":                     "Friday, 11-Sep-26 12:00:00 GMT",
		"${now+1h|asctime}":                 "Fri Sep 11 13:00:00 2026",
		"${now-24h}":                        "Thu, 10 Sep 2026 12:00:00 GMT",
		"x${repeat:3:ab}y":                  "xabababy",
		"${test_path}/member?x=1":           "/t/abc/member?x=1",
		"Location: ${test_path}":            "Location: /t/abc",
		"Host: ${host}":                     "Host: proxy.test:8080",
		"Mecone-Step: ${step}":              "Mecone-Step: 3",
		"Content-Length: ${content_length}": "Content-Length: ${content_length}",
		"${repeat:2:a}${repeat:1:b":         "${repeat:2:a}${repeat:1:b",
	}
	for in, want := range cases {
		if got := ExpandIn(in, scope); got != want {
			t.Errorf("ExpandIn(%q) = %q, want %q", in, got, want)
		}
	}
	// the single-digit day of the asctime format is padded with a space, not a zero
	firstOfMonth, err := time.Parse(time.DateOnly, "2026-09-01")
	if err != nil {
		t.Fatal(err)
	}
	early := Scope{Now: firstOfMonth}
	if got := ExpandIn("${now|asctime}", early); got != "Tue Sep  1 00:00:00 2026" {
		t.Errorf("asctime = %q", got)
	}
}

func TestCheckNewTemplates(t *testing.T) {
	for _, ok := range []string{"${now|rfc850}", "${now+1h|asctime}", "${repeat:4096:x}", "${test_path}/x"} {
		if err := CheckTemplates(ok); err != nil {
			t.Errorf("CheckTemplates(%q) = %v", ok, err)
		}
	}
	bad := []string{
		"${now|iso8601}", "${repeat:x:a}", "${repeat:3}", "${repeat:3:}", "${repeat:0:a}", "${repeat:-1:a}",
		"${repeat:2000000:a}", "${then|rfc850}",
	}
	for _, v := range bad {
		if err := CheckTemplates(v); err == nil {
			t.Errorf("CheckTemplates(%q) accepted a malformed template", v)
		}
	}
}

func TestSentBody(t *testing.T) {
	plain := Response{Body: "sent as it is"}
	if got := SentBody(plain); string(got) != plain.Body {
		t.Errorf("unencoded body = %q", got)
	}
	coded := Response{BodySize: sentBodySize, Encoding: EncodingGzip}
	zr, err := gzip.NewReader(bytes.NewReader(SentBody(coded)))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(zr)
	if err != nil || !bytes.Equal(decoded, ResponseBody(coded)) {
		t.Errorf("decoded %d bytes, %v", len(decoded), err)
	}
	// the same content has to encode to the same bytes every time, or no client could expect them
	if !bytes.Equal(SentBody(coded), SentBody(coded)) {
		t.Error("encoding the same body twice gave different bytes")
	}
}

func TestSplitRaw(t *testing.T) {
	parts, err := SplitRaw("head${pause:250ms}middle ${now}${pause:1s}tail")
	want := []RawPart{{Text: "head", Pause: shortStall}, {Text: "middle ${now}", Pause: time.Second}, {Text: "tail"}}
	if err != nil || !reflect.DeepEqual(parts, want) {
		t.Errorf("SplitRaw = %+v, %v", parts, err)
	}
	if whole, err := SplitRaw(plainText); err != nil || !reflect.DeepEqual(whole, []RawPart{{Text: plainText}}) {
		t.Errorf("a raw response with no pause split as %+v, %v", whole, err)
	}
	for _, bad := range []string{"a${pause:soon}b", "a${pause:1s", "a${pause:0s}b", "a${pause:-1s}b", "a${pause:1h}b"} {
		if _, err := SplitRaw(bad); err == nil {
			t.Errorf("SplitRaw(%q) accepted a malformed pause", bad)
		}
	}
}

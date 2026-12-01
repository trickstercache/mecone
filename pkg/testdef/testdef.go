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

// Package testdef defines the schema of Mecone test definitions and validates them.
package testdef

import (
	"slices"

	"github.com/trickstercache/mecone/pkg/proto"
)

// Test is one named, independently runnable exchange between the client, the proxy under test and
// the origin, with the behavior the proxy must exhibit.
type Test struct {
	ID        string        `yaml:"id"`
	Title     string        `yaml:"title"`
	Level     Level         `yaml:"level"`
	Refs      []Ref         `yaml:"refs,omitempty"`
	Protocols []proto.Proto `yaml:"protocols,omitempty"`
	Requires  []string      `yaml:"requires,omitempty"`
	// Isolated runs the test by itself, once every ordinary test has finished.
	Isolated  bool                 `yaml:"isolated,omitempty"`
	Responses map[string]*Response `yaml:"responses,omitempty"`
	Steps     []*Step              `yaml:"steps"`
	// AnyStep holds expectations that at least one of several steps must meet.
	AnyStep []*AnyStep `yaml:"any_step,omitempty"`

	// Suite and Group identify where the test was loaded from.
	Suite string `yaml:"-"`
	Group string `yaml:"-"`
}

// Disruptive reports whether the test can change how the proxy treats the origin for a while,
// which is why it runs by itself: it says so, or its origin drops a connection, and a proxy may
// answer other requests with errors after seeing one fail.
func (t *Test) Disruptive() bool {
	if t.Isolated {
		return true
	}
	for _, r := range t.Responses {
		if r != nil && r.breaksTheExchange() {
			return true
		}
	}
	return false
}

// IsRaw reports whether the step writes its request as bytes rather than building it.
func (s *Step) IsRaw() bool {
	return len(s.Raw) > none
}

// NeedsHTTP1Origin reports whether the test has the origin write bytes of its own, which it can
// only do on an HTTP/1.x connection from the proxy.
func (t *Test) NeedsHTTP1Origin() bool {
	for _, r := range t.Responses {
		if r != nil && r.Raw != unset {
			return true
		}
	}
	return false
}

// breaksTheExchange reports whether the response leaves the proxy with a failed or malformed
// exchange, the kind a proxy may hold against the origin afterwards.
func (r *Response) breaksTheExchange() bool {
	return r.Disconnect || r.TruncateAfter > none || r.Raw != unset
}

// RunsOver reports whether the test applies to client protocol p.
func (t *Test) RunsOver(p proto.Proto) bool {
	return len(t.Protocols) == none || slices.Contains(t.Protocols, p)
}

// Response is a response the origin gives when a request reaches it. Unless told otherwise, the
// origin answers conditional requests with 304 as RFC 9110 prescribes.
type Response struct {
	Status             int       `yaml:"status,omitempty"`
	Headers            []string  `yaml:"headers,omitempty"`
	Body               string    `yaml:"body,omitempty"`
	BodySize           int       `yaml:"body_size,omitempty"`
	Interim            []Interim `yaml:"interim,omitempty"`
	Trailers           []string  `yaml:"trailers,omitempty"`
	IgnoreConditionals bool      `yaml:"ignore_conditionals,omitempty"`
	Ranges             bool      `yaml:"ranges,omitempty"`
	Delay              Duration  `yaml:"delay,omitempty"`
	Disconnect         bool      `yaml:"disconnect,omitempty"`
	// OmitDate sends the response with no Date field.
	OmitDate bool `yaml:"omit_date,omitempty"`
	// Encoding has the origin apply a content coding to the body and label it: "gzip".
	Encoding string `yaml:"encoding,omitempty"`
	// ChunkSize sends the body in pieces of this many bytes, ChunkDelay apart.
	ChunkSize  int      `yaml:"chunk_size,omitempty"`
	ChunkDelay Duration `yaml:"chunk_delay,omitempty"`
	// TruncateAfter sends only this many bytes of the body, then drops the connection.
	TruncateAfter int `yaml:"truncate_after,omitempty"`
	// Raw is written to the connection byte for byte in place of a response.
	Raw string `yaml:"raw,omitempty"`
}

// Interim is a 1xx response the origin sends before the final response.
type Interim struct {
	Status  int      `yaml:"status"`
	Headers []string `yaml:"headers,omitempty"`
}

// Step is either a pause (Wait) or one request sent through the proxy with its expectations.
type Step struct {
	Wait *Duration `yaml:"wait,omitempty"`
	// Parallel runs this request concurrently with adjacent steps that also set parallel.
	Parallel bool `yaml:"parallel,omitempty"`
	// Over sends this step over another client protocol than the one the test is running on, for
	// what must not carry from one to the other. A target not tested over it skips the test.
	Over proto.Proto `yaml:"over,omitempty"`

	Method  string   `yaml:"method,omitempty"`
	Path    string   `yaml:"path,omitempty"`
	Query   string   `yaml:"query,omitempty"`
	Headers []string `yaml:"headers,omitempty"`
	Body    string   `yaml:"body,omitempty"`
	// BodySize sends this many predictable bytes as the request's content, in place of Body.
	BodySize int `yaml:"body_size,omitempty"`
	// Chunked sends the content without declaring its length, which HTTP/1.1 frames as chunks.
	Chunked bool `yaml:"chunked,omitempty"`
	// Trailers are sent after the content of a chunked request.
	Trailers []string `yaml:"trailers,omitempty"`

	// Raw is the request, or requests, written to the proxy byte for byte over a connection of
	// their own, in place of everything above. The replies are read without forgiving anything.
	Raw RawRequests `yaml:"raw,omitempty"`

	// Frames are HTTP/2 frames written to the proxy on a connection of their own, in place of
	// everything above. Preface replaces what a client sends before any frame: the connection
	// preface and its SETTINGS.
	Frames  []*Frame `yaml:"frames,omitempty"`
	Preface *string  `yaml:"preface,omitempty"`

	// RespondWith names the Response the origin gives if this request reaches it.
	RespondWith string `yaml:"respond_with,omitempty"`
	// Arrange marks a step that only establishes state; if its expectations fail the result is inconclusive.
	Arrange bool    `yaml:"arrange,omitempty"`
	Expect  *Expect `yaml:"expect,omitempty"`
}

// IsWait reports whether the step is a pause rather than a request.
func (s *Step) IsWait() bool {
	return s.Wait != nil
}

// Expect is what must be observed after a step's request. Header entries are "Name" (present),
// "Name: value" (combined field value equals) or "Name: ~regexp" (combined value matches).
type Expect struct {
	Status        StatusSet `yaml:"status,omitempty"`
	Headers       []string  `yaml:"headers,omitempty"`
	HeadersAbsent []string  `yaml:"headers_absent,omitempty"`
	Body          *string   `yaml:"body,omitempty"`
	Interim       []int     `yaml:"interim,omitempty"`
	Trailers      []string  `yaml:"trailers,omitempty"`
	// NoInterim requires that no 1xx response came before the final one.
	NoInterim bool `yaml:"no_interim,omitempty"`

	// Forwarded says whether the proxy must (true) or must not (false) contact the origin.
	Forwarded              *bool    `yaml:"forwarded,omitempty"`
	ForwardedHeaders       []string `yaml:"forwarded_headers,omitempty"`
	ForwardedHeadersAbsent []string `yaml:"forwarded_headers_absent,omitempty"`
	// ForwardedMethod is the method, or any of the methods, the origin must have received.
	ForwardedMethod Methods `yaml:"forwarded_method,omitempty"`
	// ForwardedTarget is the path and query the origin must have received, written from the
	// test's own URL onward: the step's path, then "?" and its query. It may be a "~regexp".
	ForwardedTarget string `yaml:"forwarded_target,omitempty"`
	// ForwardedCount bounds how many times the origin received this step's request.
	ForwardedCount *Count `yaml:"forwarded_count,omitempty"`
	// UnsolicitedCount bounds the requests the origin received for this test that no step sent.
	UnsolicitedCount *Count `yaml:"unsolicited_count,omitempty"`
	// HeaderLines and ForwardedHeaderLines bound how many separate lines a field arrives on, which
	// a combined value cannot show: two Set-Cookie lines and one merged line read the same.
	HeaderLines          map[string]Count `yaml:"header_lines,omitempty"`
	ForwardedHeaderLines map[string]Count `yaml:"forwarded_header_lines,omitempty"`
	// SameAs names response fields that must carry what they carried on an earlier step.
	SameAs *SameAs `yaml:"same_as,omitempty"`
	// BodySize is the length the response body must have; BodyOf names the scripted response
	// whose body it must equal byte for byte as the origin sent it, content coding included.
	BodySize *int   `yaml:"body_size,omitempty"`
	BodyOf   string `yaml:"body_of,omitempty"`
	// ContentOf names the scripted response whose content the body must hold once whatever content
	// coding the response names is removed, whether the origin or the proxy applied it.
	ContentOf string `yaml:"content_of,omitempty"`
	// BodyPartsOf names the scripted response whose byte ranges a multipart/byteranges body must
	// carry, each part holding the bytes its Content-Range claims; BodyParts bounds how many.
	BodyPartsOf string `yaml:"body_parts_of,omitempty"`
	BodyParts   *Count `yaml:"body_parts,omitempty"`
	// HTTPVersion is the version of the response, such as HTTP/1.1; it may be a "~regexp".
	HTTPVersion string `yaml:"http_version,omitempty"`
	// ConnectionClose says whether the response must (true) or must not (false) end the connection.
	ConnectionClose *bool `yaml:"connection_close,omitempty"`
	// Elapsed bounds how long the request took. It is the one expectation that judges time.
	Elapsed *Elapsed `yaml:"elapsed,omitempty"`
	// ForwardedBody, ForwardedBodySize, ForwardedTrailers and ForwardedVersion describe the
	// content, trailers and HTTP version of the request the origin received.
	// ForwardedBodyIntact requires the origin to have received exactly the content the step sent.
	ForwardedBodyIntact bool `yaml:"forwarded_body_intact,omitempty"`

	ForwardedBody     *string  `yaml:"forwarded_body,omitempty"`
	ForwardedBodySize *int     `yaml:"forwarded_body_size,omitempty"`
	ForwardedTrailers []string `yaml:"forwarded_trailers,omitempty"`
	ForwardedVersion  string   `yaml:"forwarded_version,omitempty"`
	// WellFormed requires everything the proxy wrote in answer to a raw step to be valid HTTP/1.x,
	// with nothing after the last reply. Replies holds an expectation for each reply, in order,
	// when a raw step sent several requests.
	WellFormed bool      `yaml:"well_formed,omitempty"`
	Replies    []*Expect `yaml:"replies,omitempty"`
	// H2 is what a step that writes HTTP/2 frames expects of the connection and its streams.
	H2 *H2Expect `yaml:"h2,omitempty"`
	// MustFail requires the request to fail before a complete response arrives.
	MustFail bool `yaml:"must_fail,omitempty"`
	// MayFail accepts a request that fails before any response arrives, such as a connection the
	// proxy resets. What the client received is then not checked; what the origin saw still is.
	MayFail bool `yaml:"may_fail,omitempty"`
	// AnyOf holds alternatives, at least one of which must be met in full, on top of whatever
	// else this expectation asks.
	AnyOf []*Expect `yaml:"any_of,omitempty"`
}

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
	"errors"
	"fmt"

	"github.com/trickstercache/mecone/pkg/proto"
	"github.com/trickstercache/mecone/pkg/protocol"
)

const (
	encodingGzip = protocol.EncodingGzip
	firstStep    = 1
)

// validateBehaviors checks the ways a response can be asked to arrive in pieces, be cut short,
// or not be an HTTP message at all.
func (r *Response) validateBehaviors() []error {
	var errs []error
	if r.Encoding != unset && r.Encoding != encodingGzip {
		errs = append(errs, fmt.Errorf("encoding %q is not supported; use %s", r.Encoding, encodingGzip))
	}
	if r.ChunkSize < none || r.ChunkDelay < noDelay || (r.ChunkDelay > noDelay && r.ChunkSize == none) {
		errs = append(errs, errors.New("chunk_size must not be negative, and chunk_delay needs a chunk_size"))
	}
	errs = append(errs, r.validateTruncation()...)
	return append(errs, r.validateRaw()...)
}

func (r *Response) validateTruncation() []error {
	switch {
	case r.TruncateAfter == none:
		return nil
	case r.TruncateAfter < none:
		return []error{errors.New("truncate_after must not be negative")}
	case r.Encoding != unset:
		return []error{errors.New("truncate_after cannot be combined with encoding, whose length is not the body's")}
	case r.TruncateAfter >= len(protocol.ResponseBody(r.Wire())):
		return []error{fmt.Errorf("truncate_after %d leaves nothing out; it must be less than the body's length", r.TruncateAfter)}
	default:
		return nil
	}
}

// validateRaw makes sure a raw response is given alone: the bytes are everything that is sent.
func (r *Response) validateRaw() []error {
	if r.Raw == unset {
		return nil
	}
	rest := *r
	rest.Raw = unset
	if rest.shapesTheMessage() {
		return []error{errors.New("raw is sent byte for byte, so nothing else about the response may be set beside it except delay")}
	}
	parts, err := protocol.SplitRaw(r.Raw)
	if err != nil {
		return []error{fmt.Errorf("raw: %w", err)}
	}
	for _, part := range parts {
		if err := protocol.CheckTemplates(part.Text); err != nil {
			return []error{fmt.Errorf("raw: %w", err)}
		}
	}
	return nil
}

func (r *Response) shapesTheMessage() bool {
	return r.Status != noStatus || r.Body != unset || r.BodySize != none || r.Encoding != unset ||
		len(r.Headers)+len(r.Interim)+len(r.Trailers)+r.ChunkSize+r.TruncateAfter > none ||
		r.IgnoreConditionals || r.Ranges || r.Disconnect || r.OmitDate
}

// validateContent checks what a request step sends as content.
func (s *Step) validateContent() []error {
	var errs []error
	if s.Body != unset && s.BodySize != none {
		errs = append(errs, errors.New("body and body_size are mutually exclusive"))
	}
	if !inRange(s.BodySize, minBodySize, maxBodySize) {
		errs = append(errs, fmt.Errorf("body_size %d must be %d-%d", s.BodySize, minBodySize, maxBodySize))
	}
	if len(s.Trailers) > none && !s.Chunked {
		errs = append(errs, errors.New("trailers follow chunked content, so they need chunked: true"))
	}
	return append(errs, checkLines("trailers", s.Trailers, sendLine)...)
}

// validateObserved checks the expectations about how a response arrived and what the origin
// received as content, beyond the fields and body.
func (e *Expect) validateObserved() []error {
	errs := append(e.validateLineCounts(), e.validateSizes()...)
	for field, value := range map[string]string{"http_version": e.HTTPVersion, "forwarded_version": e.ForwardedVersion} {
		if err := checkPattern(field, value); err != nil {
			errs = append(errs, err)
		}
	}
	errs = append(errs, checkLines("expect forwarded_trailers", e.ForwardedTrailers, expectLine)...)
	errs = append(errs, e.validateElapsed()...)
	errs = append(errs, e.validateSameAs()...)
	errs = append(errs, e.validateReplies()...)
	errs = append(errs, e.H2.validate()...)
	if e.NoInterim && len(e.Interim) > none {
		errs = append(errs, errors.New("no_interim contradicts the interim responses the step expects"))
	}
	return append(errs, e.validateFailure()...)
}

func (e *Expect) validateSizes() []error {
	var errs []error
	for field, size := range map[string]*int{"body_size": e.BodySize, "forwarded_body_size": e.ForwardedBodySize} {
		if size != nil && *size < none {
			errs = append(errs, fmt.Errorf("%s must not be negative", field))
		}
	}
	if e.BodyParts != nil && e.BodyPartsOf == unset {
		errs = append(errs, errors.New("body_parts counts the parts of body_parts_of, which is not set"))
	}
	return append(errs, checkCount("body_parts", e.BodyParts)...)
}

func (e *Expect) validateLineCounts() []error {
	var errs []error
	for field, counts := range map[string]map[string]Count{"header_lines": e.HeaderLines, "forwarded_header_lines": e.ForwardedHeaderLines} {
		for name, c := range counts {
			if !validToken(name) {
				errs = append(errs, fmt.Errorf("%s: %q is not a valid field name", field, name))
			}
			errs = append(errs, checkCount(field+" "+name, &c)...)
		}
	}
	return errs
}

func (e *Expect) validateElapsed() []error {
	switch {
	case e.Elapsed == nil:
		return nil
	case e.Elapsed.Min < noDelay || e.Elapsed.Max < noDelay:
		return []error{errors.New("elapsed bounds must not be negative")}
	case e.Elapsed.Min == noDelay && e.Elapsed.Max == noDelay:
		return []error{errors.New("elapsed needs a min or a max")}
	case e.Elapsed.Max > noDelay && e.Elapsed.Min > e.Elapsed.Max:
		return []error{errors.New("elapsed has a min above its max")}
	default:
		return nil
	}
}

func (e *Expect) validateSameAs() []error {
	if e.SameAs == nil {
		return nil
	}
	var errs []error
	if len(e.SameAs.Headers) == none {
		errs = append(errs, errors.New("same_as names no headers to compare"))
	}
	return append(errs, checkLines("same_as headers", e.SameAs.Headers, nameLine)...)
}

// validateFailure rejects expectations about a response beside one that there must be none.
func (e *Expect) validateFailure() []error {
	switch {
	case !e.MustFail:
		return nil
	case e.MayFail:
		return []error{errors.New("must_fail and may_fail contradict each other")}
	case e.describesResponse():
		return []error{errors.New("must_fail leaves no response to expect anything of")}
	default:
		return nil
	}
}

func (e *Expect) describesResponse() bool {
	return len(e.Status)+len(e.Headers)+len(e.HeadersAbsent)+len(e.Trailers)+len(e.Interim)+len(e.HeaderLines)+len(e.AnyOf) > none ||
		e.describesBody() || len(e.Replies) > none || e.NoInterim || e.SameAs != nil || e.HTTPVersion != unset || e.ConnectionClose != nil
}

func (e *Expect) describesBody() bool {
	return e.Body != nil || e.BodySize != nil || e.BodyOf != unset || e.ContentOf != unset || e.BodyPartsOf != unset
}

// hasForwardedContent reports whether the expectation says anything about the content, trailers,
// version or field lines of the request the origin received.
func (e *Expect) hasForwardedContent() bool {
	return e.ForwardedBody != nil || e.ForwardedBodySize != nil || e.ForwardedBodyIntact || e.ForwardedVersion != unset ||
		len(e.ForwardedTrailers)+len(e.ForwardedHeaderLines) > none
}

// validateReferences checks what an expectation says about other parts of its test: the earlier
// step it compares with, and the response whose body it expects.
func (t *Test) validateReferences(index int, e *Expect) []error {
	if e == nil {
		return nil
	}
	errs := t.validateNamedBodies(e)
	if e.SameAs != nil && !t.isEarlierRequest(e.SameAs.Step, index) {
		errs = append(errs, fmt.Errorf("same_as step %d must be an earlier request step", e.SameAs.Step))
	}
	for _, alt := range e.AnyOf {
		errs = append(errs, t.validateReferences(index, alt)...)
	}
	return errs
}

func (t *Test) validateNamedBodies(e *Expect) []error {
	var errs []error
	for field, name := range map[string]string{"body_of": e.BodyOf, "content_of": e.ContentOf, "body_parts_of": e.BodyPartsOf} {
		if name != unset && t.Responses[name] == nil {
			errs = append(errs, fmt.Errorf("%s names unknown response %q", field, name))
		}
	}
	return errs
}

func (t *Test) isEarlierRequest(step, index int) bool {
	return step >= firstStep && step <= index && t.Steps[step-firstStep].isRequest()
}

const (
	fewestAlternatives = 2
	oneProtocol        = 1
)

// validateAnyStep checks the expectations that one of several steps must meet.
func (t *Test) validateAnyStep() []error {
	var errs []error
	for i, group := range t.AnyStep {
		for _, err := range t.validateStepGroup(group) {
			errs = append(errs, fmt.Errorf("any_step[%d]: %w", i, err))
		}
	}
	return errs
}

func (t *Test) validateStepGroup(group *AnyStep) []error {
	if group == nil || group.Expect == nil {
		return []error{errors.New("steps and an expectation are both required")}
	}
	errs := t.validateGroupSteps(group.Steps)
	if group.Expect.MustFail || group.Expect.MayFail {
		errs = append(errs, errors.New("must_fail and may_fail belong on a step, not on an expectation several steps share"))
	}
	errs = append(errs, group.Expect.validate()...)
	return append(errs, t.validateNamedBodies(group.Expect)...)
}

func (t *Test) validateGroupSteps(steps []int) []error {
	var errs []error
	if len(steps) < fewestAlternatives {
		errs = append(errs, errors.New("at least two steps are needed; an expectation of one step belongs on that step"))
	}
	for _, n := range steps {
		if !t.isEarlierRequest(n, len(t.Steps)) {
			errs = append(errs, fmt.Errorf("step %d is not a request step of this test", n))
		}
	}
	return errs
}

// validateRaw checks a step that writes its requests as bytes: nothing else may shape them, each
// must parse as far as its templates go, and the test has to say it runs over HTTP/1.1 only.
func (s *Step) validateRaw(t *Test) []error {
	if !s.IsRaw() {
		return s.validateRawOnly()
	}
	var errs []error
	if s.addressesRequest() || s.hasContent() || s.Over != unset || s.WritesFrames() {
		errs = append(errs, errors.New("raw is everything the step sends, so method, path, query, headers, content and over may not be set beside it"))
	}
	if len(t.Protocols) != oneProtocol || t.Protocols[none] != proto.H1 {
		errs = append(errs, errors.New("a test with a raw step is written in HTTP/1.x and must say protocols: [h1]"))
	}
	return append(errs, checkRaws(s.Raw)...)
}

func checkRaws(raws []string) []error {
	var errs []error
	for i, raw := range raws {
		if err := checkRaw(raw); err != nil {
			errs = append(errs, fmt.Errorf("raw[%d]: %w", i, err))
		}
	}
	return errs
}

// validateRawOnly rejects, on a step that is not raw, the expectations only a raw step can meet.
func (s *Step) validateRawOnly() []error {
	if s.Expect != nil && (s.Expect.WellFormed || len(s.Expect.Replies) > none) {
		return []error{errors.New("well_formed and replies describe the answer to a raw step")}
	}
	return nil
}

func checkRaw(raw string) error {
	if raw == unset {
		return errors.New("a raw request must not be empty")
	}
	parts, err := protocol.SplitRaw(raw)
	if err != nil {
		return err
	}
	for _, part := range parts {
		if err := protocol.CheckTemplates(part.Text); err != nil {
			return err
		}
	}
	return nil
}

// validateReplies checks the expectations a raw step holds for each of its replies.
func (e *Expect) validateReplies() []error {
	var errs []error
	for i, reply := range e.Replies {
		for _, err := range reply.validateReply() {
			errs = append(errs, fmt.Errorf("replies[%d]: %w", i, err))
		}
	}
	return errs
}

func (e *Expect) validateReply() []error {
	switch {
	case e == nil || len(e.Replies)+len(e.AnyOf) > none:
		return []error{errors.New("must be a plain expectation, with no replies or any_of of its own")}
	case e.Forwarded != nil || e.hasForwardedDetails() || e.MustFail || e.MayFail:
		return []error{errors.New("what reached the origin, and whether the step may fail, belong on the step's own expectation")}
	default:
		return e.validateOwn()
	}
}

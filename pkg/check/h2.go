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
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/trickstercache/mecone/pkg/testdef"
)

// orSep joins the error codes any one of which would do
const orSep = " or "

// checkH2 checks what a step that wrote HTTP/2 frames expects of its stream and its connection.
func checkH2(e *testdef.Expect, o Observation) []string {
	if e.H2 == nil {
		return nil
	}
	seen := o.H2
	if seen == nil {
		return []string{"the step expects something of an HTTP/2 connection, but nothing was observed of one"}
	}
	return slices.Concat(
		checkRejected(e.H2, o.Status, seen),
		checkErrorCode("the stream was reset with", "the stream was not reset", e.H2.StreamError, seen.StreamError),
		checkConnectionError(e.H2.ConnectionError, seen),
		checkEitherError(e.H2.Error, seen),
		checkAcks(e.H2, seen),
	)
}

// checkRejected passes when a malformed request was refused in any of the ways a server may:
// by resetting its stream, by ending the connection, or by answering with an error status.
func checkRejected(want *testdef.H2Expect, status int, seen *H2Observation) []string {
	refused := seen.StreamError != matched || seen.ConnectionError != matched || seen.Closed || status >= http.StatusBadRequest
	if !want.Rejected || refused {
		return nil
	}
	if status == none {
		return []string{"the request was neither answered nor refused: no response, no reset and no connection error arrived"}
	}
	return []string{fmt.Sprintf("the request was answered with status %d, and neither its stream nor the connection was ended with an error", status)}
}

func checkErrorCode(got, absent string, want []string, code string) []string {
	switch {
	case len(want) == none || slices.Contains(want, code):
		return nil
	case code == matched:
		return []string{fmt.Sprintf("%s, want it ended with %s", absent, strings.Join(want, orSep))}
	default:
		return []string{fmt.Sprintf("%s %s, want %s", got, code, strings.Join(want, orSep))}
	}
}

// checkConnectionError accepts a connection closed with no GOAWAY: an endpoint that meets a
// connection error is asked to send one first, and required only to close.
func checkConnectionError(want []string, seen *H2Observation) []string {
	if seen.ConnectionError == matched && seen.Closed {
		return nil
	}
	return checkErrorCode("the connection was ended with GOAWAY", "the connection was left open", want, seen.ConnectionError)
}

// checkEitherError passes when the stream was reset, or the connection ended, with one of the
// codes: for a fault a peer may answer at either level.
func checkEitherError(want []string, seen *H2Observation) []string {
	if len(want) == none || slices.Contains(want, seen.StreamError) || len(checkConnectionError(want, seen)) == none {
		return nil
	}
	got := strings.TrimSpace(seen.StreamError + " " + seen.ConnectionError)
	if got == matched {
		got = "neither"
	}
	return []string{fmt.Sprintf("the stream or the connection had to end with %s; what came was %s", strings.Join(want, orSep), got)}
}

func checkAcks(want *testdef.H2Expect, seen *H2Observation) []string {
	var msgs []string
	if want.SettingsAcked && !seen.SettingsAcked {
		msgs = append(msgs, "the client's SETTINGS frame was not acknowledged")
	}
	if want.PingAcked && !seen.PingAcked {
		msgs = append(msgs, "the client's PING frame was not acknowledged")
	}
	if want.NoPush && seen.Pushed {
		msgs = append(msgs, "the proxy sent a PUSH_PROMISE, which the client had turned off")
	}
	return msgs
}

// allowsFailure reports whether a step is satisfied by a request that got no response: it says
// so outright, or it, or one of its alternatives, expects an HTTP/2 request to be refused.
func allowsFailure(e *testdef.Expect) bool {
	if e == nil {
		return false
	}
	return e.MayFail || e.MustFail || e.H2.AllowsFailure() || slices.ContainsFunc(e.AnyOf, refuses)
}

func refuses(alt *testdef.Expect) bool {
	return alt.H2.AllowsFailure()
}

// checkRefusals applies a step's alternatives to a request that got no response, when one of
// them is that it be refused. Alternatives that are all about a response stay unjudged, as they
// always were for a request that was allowed to fail.
func checkRefusals(alternatives []*testdef.Expect, o Observation, seen scene) []string {
	if !slices.ContainsFunc(alternatives, refuses) {
		return nil
	}
	return checkAnyOf(alternatives, o, seen)
}

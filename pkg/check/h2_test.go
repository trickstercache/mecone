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
	"testing"

	"github.com/trickstercache/mecone/pkg/testdef"
)

const (
	protocolError = "PROTOCOL_ERROR"
	frameSize     = "FRAME_SIZE_ERROR"
	noError       = "NO_ERROR"
	wrongGoAway   = "ended with GOAWAY NO_ERROR, want PROTOCOL_ERROR or FRAME_SIZE_ERROR"
)

func h2(o H2Observation) Observation {
	return Observation{Err: errors.New("no response arrived"), H2: &o}
}

func answered(status int, o H2Observation) Observation {
	return Observation{Status: status, H2: &o}
}

func TestH2Rejected(t *testing.T) {
	rejected := &testdef.Expect{H2: &testdef.H2Expect{Rejected: true}}
	runCases(t, []stepCase{
		{"the stream was reset", rejected, h2(H2Observation{StreamError: protocolError}), nil, passes},
		{"the connection was ended", rejected, h2(H2Observation{ConnectionError: protocolError}), nil, passes},
		{"the connection was closed", rejected, h2(H2Observation{Closed: true}), nil, passes},
		{"an error status came back", rejected, answered(http.StatusBadRequest, H2Observation{}), nil, passes},
		{"the request was answered", rejected, answered(http.StatusOK, H2Observation{}), nil, "answered with status 200"},
		{"nothing happened at all", rejected, h2(H2Observation{}), nil, "neither answered nor refused"},
		{"nothing was observed", rejected, Observation{Status: http.StatusOK}, nil, "nothing was observed"},
		{"a failure nobody allowed", &testdef.Expect{H2: &testdef.H2Expect{PingAcked: true}}, h2(H2Observation{PingAcked: true}), nil, "request failed: no response arrived"},
	})
}

func TestH2ErrorCodes(t *testing.T) {
	stream := &testdef.Expect{H2: &testdef.H2Expect{StreamError: []string{protocolError}}}
	connection := &testdef.Expect{H2: &testdef.H2Expect{ConnectionError: []string{protocolError, frameSize}}}
	runCases(t, []stepCase{
		{"the stream error expected", stream, h2(H2Observation{StreamError: protocolError}), nil, passes},
		{"another stream error", stream, h2(H2Observation{StreamError: "CANCEL"}), nil, "the stream was reset with CANCEL, want PROTOCOL_ERROR"},
		{"no stream error", stream, answered(http.StatusOK, H2Observation{}), nil, "the stream was not reset, want it ended with PROTOCOL_ERROR"},
		{"one of the connection errors expected", connection, h2(H2Observation{ConnectionError: frameSize}), nil, passes},
		{"closed without saying why", connection, h2(H2Observation{Closed: true}), nil, passes},
		{"another connection error", connection, h2(H2Observation{ConnectionError: noError, Closed: true}), nil, wrongGoAway},
		{"the connection stayed open", connection, answered(http.StatusOK, H2Observation{}), nil, "the connection was left open"},
	})
}

func TestH2EitherError(t *testing.T) {
	either := &testdef.Expect{H2: &testdef.H2Expect{Error: []string{frameSize}}}
	runCases(t, []stepCase{
		{"the stream ended with it", either, h2(H2Observation{StreamError: frameSize}), nil, passes},
		{"the connection ended with it", either, h2(H2Observation{ConnectionError: frameSize}), nil, passes},
		{"the connection just closed", either, h2(H2Observation{Closed: true}), nil, passes},
		{"another code", either, h2(H2Observation{StreamError: protocolError}), nil, "had to end with FRAME_SIZE_ERROR; what came was PROTOCOL_ERROR"},
		{"no error at all", either, answered(http.StatusOK, H2Observation{}), nil, "what came was neither"},
	})
}

func TestH2Housekeeping(t *testing.T) {
	all := &testdef.Expect{H2: &testdef.H2Expect{SettingsAcked: true, PingAcked: true, NoPush: true}}
	runCases(t, []stepCase{
		{"everything acknowledged", all, answered(http.StatusOK, H2Observation{SettingsAcked: true, PingAcked: true}), nil, passes},
		{"settings not acknowledged", all, answered(http.StatusOK, H2Observation{PingAcked: true}), nil, "SETTINGS frame was not acknowledged"},
		{"ping not acknowledged", all, answered(http.StatusOK, H2Observation{SettingsAcked: true}), nil, "PING frame was not acknowledged"},
		{"a push arrived", all, answered(http.StatusOK, H2Observation{SettingsAcked: true, PingAcked: true, Pushed: true}), nil, "sent a PUSH_PROMISE"},
		{"no h2 expectation", &testdef.Expect{}, answered(http.StatusOK, H2Observation{Pushed: true}), nil, passes},
	})
}

func TestH2RefusalAsAnAlternative(t *testing.T) {
	either := &testdef.Expect{AnyOf: []*testdef.Expect{
		{H2: &testdef.H2Expect{Error: []string{frameSize}}},
		{Status: testdef.StatusSet{http.StatusOK}},
	}}
	runCases(t, []stepCase{
		{"refused, as one alternative allows", either, h2(H2Observation{ConnectionError: frameSize}), nil, passes},
		{"served, as the other allows", either, answered(http.StatusOK, H2Observation{}), nil, passes},
		{"refused another way", either, h2(H2Observation{ConnectionError: protocolError}), nil, "none of the alternatives held"},
		{"no expectation at all", nil, h2(H2Observation{}), nil, "request failed"},
	})
	// alternatives that are all about a response are not judged when a step may fail
	lenient := &testdef.Expect{MayFail: true, AnyOf: []*testdef.Expect{{Status: testdef.StatusSet{http.StatusOK}}}}
	runCases(t, []stepCase{{"a failure that was allowed", lenient, h2(H2Observation{}), nil, passes}})
}

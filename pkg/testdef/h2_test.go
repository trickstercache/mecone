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

	"github.com/trickstercache/mecone/pkg/proto"
)

const sixteen = 16

func framesTest(mutate func(*Test)) *Test {
	x := validTest()
	x.Protocols = []proto.Proto{proto.H2C, proto.H2}
	x.Steps = []*Step{{Frames: []*Frame{{Type: FrameHeaders, Stream: firstStep, Request: http.MethodGet, EndStream: true}}}}
	mutate(x)
	return x
}

func TestFrameSteps(t *testing.T) {
	ok := framesTest(func(x *Test) {
		x.Steps[none].Frames = append(x.Steps[none].Frames,
			&Frame{Type: "0xff", Payload: new(shortBody)},
			&Frame{Type: FrameData, Stream: firstStep, DataSize: cutAt, Pause: pieceGap},
			&Frame{Type: FrameHeaders, Stream: thirdStep, Fields: []string{":path: ${test_path}", "x: ${repeat:3:a}"}},
		)
		x.Steps[none].Expect = &Expect{H2: &H2Expect{Rejected: true, StreamError: []string{"PROTOCOL_ERROR"}, ConnectionError: []string{"FRAME_SIZE_ERROR"}}}
	})
	if err := ok.Validate(); err != nil || !ok.Steps[none].WritesFrames() {
		t.Errorf("a valid frames step was rejected: %v", err)
	}
	preface := framesTest(func(x *Test) { x.Steps = []*Step{{Preface: new(shortBody)}} })
	if err := preface.Validate(); err != nil || !preface.Steps[none].WritesFrames() {
		t.Errorf("a step that only replaces the preface was rejected: %v", err)
	}
	for name, mutate := range invalidFrameSteps {
		if framesTest(mutate).Validate() == nil {
			t.Errorf("%s: expected a validation error", name)
		}
	}
}

func TestPortableFrameStep(t *testing.T) {
	portable := framesTest(func(x *Test) { x.Protocols = []proto.Proto{proto.H2C, proto.H2, proto.H3} })
	if err := portable.Validate(); err != nil {
		t.Errorf("a request of headers and data over all three protocols was rejected: %v", err)
	}
}

var invalidFrameSteps = map[string]func(*Test){
	"frames beside a method": func(x *Test) { x.Steps[none].Method = http.MethodGet },
	"frames beside raw":      func(x *Test) { x.Steps[none].Raw = RawRequests{rawRequest} },
	"a ping over h3": func(x *Test) {
		x.Protocols = []proto.Proto{proto.H3}
		x.Steps[none].Frames = []*Frame{{Type: FramePing}}
	},
	"a preface over h3": func(x *Test) { x.Protocols = []proto.Proto{proto.H2, proto.H3}; x.Steps[none].Preface = new(shortBody) },
	"a payload over h3": func(x *Test) {
		x.Protocols = []proto.Proto{proto.H3}
		x.Steps[none].Frames[none].Payload = new(shortBody)
	},
	"frames over every proto":  func(x *Test) { x.Protocols = nil },
	"frames over h1":           func(x *Test) { x.Protocols = []proto.Proto{proto.H1, proto.H2} },
	"a nil frame":              func(x *Test) { x.Steps[none].Frames = []*Frame{nil} },
	"an unknown frame type":    func(x *Test) { x.Steps[none].Frames[none].Type = "greeting" },
	"a frame type too large":   func(x *Test) { x.Steps[none].Frames[none].Type = "256" },
	"request on a data frame":  func(x *Test) { x.Steps[none].Frames = []*Frame{{Type: FrameData, Request: http.MethodGet}} },
	"request that is no token": func(x *Test) { x.Steps[none].Frames[none].Request = badMethod },
	"data and a size":          func(x *Test) { x.Steps[none].Frames = []*Frame{{Type: FrameData, Data: shortBody, DataSize: cutAt}} },
	"a negative repeat":        func(x *Test) { x.Steps[none].Frames[none].Repeat = -cutAt },
	"an unknown either code":   func(x *Test) { x.Steps[none].Expect = &Expect{H2: &H2Expect{Error: []string{"OOPS"}}} },
	"a negative pause":         func(x *Test) { x.Steps[none].Frames[none].Pause = -pieceGap },
	"a bad template":           func(x *Test) { x.Steps[none].Frames[none].Fields = []string{"x: ${nowhere}"} },
	"an unknown error code":    func(x *Test) { x.Steps[none].Expect = &Expect{H2: &H2Expect{StreamError: []string{"OOPS"}}} },
}

func TestH2ExpectationNeedsFrames(t *testing.T) {
	x := validTest()
	withExpect(&Expect{H2: &H2Expect{Rejected: true}})(x)
	if x.Validate() == nil {
		t.Error("h2 on a step that writes no frames was accepted")
	}
	raw := rawTest(func(x *Test) { x.Steps[none].Frames = []*Frame{{Type: FramePing}} })
	if raw.Validate() == nil {
		t.Error("raw beside frames was accepted")
	}
	var nothing *H2Expect
	if nothing.AllowsFailure() || !(&H2Expect{ConnectionError: []string{"NO_ERROR"}}).AllowsFailure() || (&H2Expect{PingAcked: true}).AllowsFailure() {
		t.Error("only an expectation that the request is refused allows it to go unanswered")
	}
	if n, ok := (&Frame{Type: "0x10"}).TypeNumber(); !ok || n != sixteen {
		t.Errorf("frame type number = %d, %v", n, ok)
	}
}

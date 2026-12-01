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

package report

import (
	"slices"
	"strings"

	"github.com/trickstercache/mecone/pkg/results"
)

// notes finds the remarks a report prints beside one of its tests, suites or targets.
type notes []results.Note

const (
	// codeMark sets a test or suite ID in code type
	codeMark = "`"
)

// covers reports whether a note applies to a target: one that names no targets applies to all.
func covers(n results.Note, target string) bool {
	return len(n.Targets) == none || slices.Contains(n.Targets, target)
}

// forTest returns the remarks about a test as it ran on a target.
func (ns notes) forTest(target, id string) []string {
	var out []string
	for _, n := range ns {
		if slices.Contains(n.Tests, id) && covers(n, target) {
			out = append(out, n.Text)
		}
	}
	return out
}

// forSuite returns the remarks about a suite as it ran on a target.
func (ns notes) forSuite(target, suite string) []string {
	var out []string
	for _, n := range ns {
		if slices.Contains(n.Suites, suite) && covers(n, target) {
			out = append(out, n.Text)
		}
	}
	return out
}

// forTarget returns the remarks about a target as a whole, which name no test or suite.
func (ns notes) forTarget(target string) []string {
	var out []string
	for _, n := range ns {
		if len(n.Tests)+len(n.Suites) == none && slices.Contains(n.Targets, target) {
			out = append(out, n.Text)
		}
	}
	return out
}

// scoped returns the notes about particular tests or suites of one target. A report lists them
// under the target, because a note on a test that passed has no finding to sit beside.
func (ns notes) scoped(target string) []results.Note {
	var out []results.Note
	for _, n := range ns {
		if len(n.Tests)+len(n.Suites) > none && slices.Contains(n.Targets, target) {
			out = append(out, n)
		}
	}
	return out
}

// general returns the notes that hold for every target, which a report lists once near its top.
func (ns notes) general() []results.Note {
	var out []results.Note
	for _, n := range ns {
		if len(n.Targets) == none {
			out = append(out, n)
		}
	}
	return out
}

// subject names what a general note is about, for the line that introduces it.
func subject(n results.Note) string {
	var parts []string
	for _, id := range n.Tests {
		parts = append(parts, codeMark+id+codeMark)
	}
	for _, s := range n.Suites {
		parts = append(parts, "suite "+codeMark+s+codeMark)
	}
	return strings.Join(parts, listSep)
}

// testID recovers a test's ID from a result key, which adds the client protocol in brackets.
func testID(key string) string {
	id, _, _ := strings.Cut(key, " [")
	return id
}

// oneLine keeps a note on the line of the list item it belongs to, whatever its source wrapping.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

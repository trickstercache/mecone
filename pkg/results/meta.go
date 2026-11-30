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

package results

const (
	// CompareVersions says a report differs from its baseline in the product versions tested.
	CompareVersions = "versions"
	// CompareTests says a report differs from its baseline in the tests it ran.
	CompareTests = "tests"
)

// Build describes the binary that produced a report.
type Build struct {
	// Go is the toolchain the binary was compiled with.
	Go string `json:"go,omitempty" yaml:"go,omitempty"`
	// Module is the Go version the module declares, which selects that release's default behaviors.
	Module string `json:"module,omitempty" yaml:"module,omitempty"`
}

// Corpus identifies the set of tests a report ran, so two reports can tell whether they measured
// the same thing.
type Corpus struct {
	// Label names the corpus for readers, such as "Q3 2026 tests".
	Label string `json:"label,omitempty" yaml:"label,omitempty"`
	// Ref is the revision the suites were taken from, when they were not the built-in ones.
	Ref string `json:"ref,omitempty" yaml:"ref,omitempty"`
	// Tests is how many tests were selected.
	Tests int `json:"tests" yaml:"tests"`
	// Digest changes whenever any selected test's definition does.
	Digest string `json:"digest,omitempty" yaml:"digest,omitempty"`
}

// Baseline describes the earlier report this one is compared against.
type Baseline struct {
	// Label names the baseline for readers, such as "2026 Q3".
	Label string `json:"label,omitempty" yaml:"label,omitempty"`
	// Compares is the one thing meant to differ from the baseline: CompareVersions or CompareTests.
	Compares string `json:"compares,omitempty" yaml:"compares,omitempty"`
}

// Note is a remark a report prints beside the tests, suites or targets it names. A note that
// names targets applies only to them; one that names none applies to every target.
type Note struct {
	Tests   []string `json:"tests,omitempty" yaml:"tests,omitempty"`
	Suites  []string `json:"suites,omitempty" yaml:"suites,omitempty"`
	Targets []string `json:"targets,omitempty" yaml:"targets,omitempty"`
	Text    string   `json:"text" yaml:"text"`
}

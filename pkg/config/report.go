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

package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/trickstercache/mecone/pkg/results"

	"go.yaml.in/yaml/v3"
)

// ReportFile describes one published report: what it is called, what it is compared against, and
// the prose that explains it. Paths in it are relative to the file itself.
type ReportFile struct {
	Title string `yaml:"title"`
	// Catalog is the configuration file whose targets the report tests.
	Catalog  string         `yaml:"catalog,omitempty"`
	Output   ReportOutput   `yaml:"output,omitempty"`
	Corpus   ReportCorpus   `yaml:"corpus,omitempty"`
	Baseline ReportBaseline `yaml:"baseline,omitempty"`
	// Introduction is Markdown printed at the top of the report.
	Introduction string         `yaml:"introduction,omitempty"`
	Notes        []results.Note `yaml:"notes,omitempty"`

	// Dir is the directory holding the file, which its relative paths resolve against.
	Dir string `yaml:"-"`
}

// ReportOutput names the files a report is written to.
type ReportOutput struct {
	// Report is the rendered Markdown.
	Report string `yaml:"report,omitempty"`
	// Data is the full results, as YAML or JSON according to its extension.
	Data string `yaml:"data,omitempty"`
	// CSV is one row per request.
	CSV string `yaml:"csv,omitempty"`
}

// ReportCorpus says which tests a report runs.
type ReportCorpus struct {
	Label string `yaml:"label,omitempty"`
	// Ref is the revision the suites were taken from, recorded for readers of the report.
	Ref string `yaml:"ref,omitempty"`
	// SuitesDir loads the suites from a directory instead of the built-in set.
	SuitesDir string `yaml:"suites_dir,omitempty"`
}

// ReportBaseline names the earlier results a report is compared against.
type ReportBaseline struct {
	Data  string `yaml:"data,omitempty"`
	Label string `yaml:"label,omitempty"`
	// Compares is the one thing meant to differ from the baseline: "versions" or "tests".
	Compares string `yaml:"compares,omitempty"`
}

// Scope is everything a report's notes may name.
type Scope struct {
	Tests   []string
	Suites  []string
	Targets []string
}

// LoadReport reads, decodes and validates the report file at path.
func LoadReport(path string) (*ReportFile, error) {
	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	r := new(ReportFile)
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(r); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	r.Dir = filepath.Dir(path)
	if err := r.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

// Validate reports every problem with the report file as one joined error.
func (r *ReportFile) Validate() error {
	var errs []error
	if strings.TrimSpace(r.Title) == unset {
		errs = append(errs, errors.New("title is required"))
	}
	if c := r.Baseline.Compares; c != unset && c != results.CompareVersions && c != results.CompareTests {
		errs = append(errs, fmt.Errorf("baseline.compares %q is not %s or %s", c, results.CompareVersions, results.CompareTests))
	}
	for i, n := range r.Notes {
		if err := validateNote(n); err != nil {
			errs = append(errs, fmt.Errorf("notes[%d]: %w", i, err))
		}
	}
	return errors.Join(errs...)
}

func validateNote(n results.Note) error {
	switch {
	case strings.TrimSpace(n.Text) == unset:
		return errors.New("text is required")
	case len(n.Tests)+len(n.Suites)+len(n.Targets) == none:
		return errors.New("name the tests, suites or targets it is about; text for the whole report belongs in introduction")
	default:
		return nil
	}
}

// Path resolves a relative path against the directory holding the report file.
func (r *ReportFile) Path(p string) string {
	if p == unset || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(r.Dir, p)
}

// CheckScope reports every test, suite or target a note names that the report does not contain,
// so a renamed test cannot leave its note behind unnoticed.
func (r *ReportFile) CheckScope(s Scope) error {
	var errs []error
	for i, n := range r.Notes {
		errs = append(errs, unknownNames(i, "test", n.Tests, s.Tests)...)
		errs = append(errs, unknownNames(i, "suite", n.Suites, s.Suites)...)
		errs = append(errs, unknownNames(i, "target", n.Targets, s.Targets)...)
	}
	return errors.Join(errs...)
}

func unknownNames(note int, kind string, names, known []string) []error {
	var errs []error
	for _, name := range names {
		if !slices.Contains(known, name) {
			errs = append(errs, fmt.Errorf("notes[%d]: %s %q is not part of this report", note, kind, name))
		}
	}
	return errs
}

// Apply copies the report file's prose and labels into a report, replacing any it already holds.
func (r *ReportFile) Apply(rep *results.Report) {
	rep.Title, rep.Introduction, rep.Notes = r.Title, strings.TrimSpace(r.Introduction), slices.Clone(r.Notes)
	if r.Baseline != (ReportBaseline{}) {
		rep.Baseline = &results.Baseline{Label: r.Baseline.Label, Compares: r.Baseline.Compares}
	}
	if r.Corpus.Label == unset && r.Corpus.Ref == unset {
		return
	}
	if rep.Corpus == nil {
		rep.Corpus = new(results.Corpus)
	}
	rep.Corpus.Label, rep.Corpus.Ref = r.Corpus.Label, r.Corpus.Ref
}

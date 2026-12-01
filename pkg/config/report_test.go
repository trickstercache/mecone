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
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trickstercache/mecone/pkg/proto"
	"github.com/trickstercache/mecone/pkg/results"
)

const (
	reportName   = "report.yaml"
	reportTitle  = "A quarterly report"
	baselineName = "data/previous.yaml"
	corpusLabel  = "last quarter's tests"
	corpusRef    = "abc1234"
	knownTest    = "storage-no-store"
	knownSuite   = "caching"
	knownTarget  = "nginx"
	testedTag    = "1.30.8-alpine"
	statedVer    = "1.30.8"

	wantNotes     = 2
	wantScopeErrs = 3
	keptTests     = 7

	fullReport = `
title: A quarterly report
catalog: ../catalog/mecone.yaml
output:
  report: out/report.md
  data: out/data.yaml
  csv: out/rows.csv
corpus:
  label: last quarter's tests
  ref: abc1234
  suites_dir: old-suites
baseline:
  data: data/previous.yaml
  label: last quarter
  compares: versions
introduction: |
  Why this report exists.

notes:
  - tests: [storage-no-store]
    text: a note about one test
  - targets: [nginx]
    suites: [caching]
    text: a note about one suite on one target
`
)

func loadReportBody(t *testing.T, body string) (*ReportFile, error) {
	t.Helper()
	return LoadReport(write(t, t.TempDir(), reportName, body))
}

func TestLoadReport(t *testing.T) {
	r, err := loadReportBody(t, fullReport)
	if err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(r.Dir, reportName)
	assertAll(t, map[string]bool{
		"the title is read":                          r.Title == reportTitle,
		"the comparison is read":                     r.Baseline.Compares == results.CompareVersions,
		"both notes are read":                        len(r.Notes) == wantNotes,
		"the corpus label is read":                   r.Corpus.Label == corpusLabel,
		"the corpus ref is read":                     r.Corpus.Ref == corpusRef,
		"the CSV path is read":                       r.Output.CSV != unset,
		"a relative path resolves beside the file":   r.Path(r.Baseline.Data) == filepath.Join(r.Dir, baselineName),
		"an empty path stays empty":                  r.Path(unset) == unset,
		"an absolute path is left as it was written": r.Path(abs) == abs,
	})
}

// assertAll fails the test for every named fact that does not hold.
func assertAll(t *testing.T, facts map[string]bool) {
	t.Helper()
	for what, ok := range facts {
		if !ok {
			t.Errorf("not true: %s", what)
		}
	}
}

func TestLoadReportInvalid(t *testing.T) {
	cases := map[string]string{
		"title is required":          "catalog: c.yaml\n",
		"baseline.compares":          "title: t\nbaseline: {compares: everything}\n",
		"text is required":           "title: t\nnotes: [{tests: [a]}]\n",
		"belongs in introduction":    "title: t\nnotes: [{text: about nothing}]\n",
		"field nonsense not found":   "title: t\nnonsense: true\n",
		"cannot unmarshal":           "title: [not, a, string]\n",
		"notes[1]: text is required": "title: t\nnotes: [{tests: [a], text: fine}, {suites: [b]}]\n",
	}
	for want, body := range cases {
		if _, err := loadReportBody(t, body); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error = %v, want one containing %q", body, err, want)
		}
	}
	if _, err := LoadReport(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Error("a missing report file loaded")
	}
}

func TestReportCheckScope(t *testing.T) {
	r, err := loadReportBody(t, fullReport)
	if err != nil {
		t.Fatal(err)
	}
	known := Scope{Tests: []string{knownTest}, Suites: []string{knownSuite}, Targets: []string{knownTarget}}
	if err := r.CheckScope(known); err != nil {
		t.Errorf("a report whose notes name only known things was rejected: %v", err)
	}
	err = r.CheckScope(Scope{})
	if err == nil {
		t.Fatal("notes naming unknown tests, suites and targets were accepted")
	}
	for _, want := range []string{`test "` + knownTest, `suite "` + knownSuite, `target "` + knownTarget} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
	if got := strings.Count(err.Error(), "is not part of this report"); got != wantScopeErrs {
		t.Errorf("%d names were reported, want %d", got, wantScopeErrs)
	}
}

func TestReportApply(t *testing.T) {
	r, err := loadReportBody(t, fullReport)
	if err != nil {
		t.Fatal(err)
	}
	rep := &results.Report{Corpus: &results.Corpus{Tests: keptTests}}
	r.Apply(rep)
	// results that carry no corpus yet still get the label
	bare := new(results.Report)
	r.Apply(bare)
	if rep.Baseline == nil || bare.Corpus == nil {
		t.Fatalf("baseline = %+v, created corpus = %+v", rep.Baseline, bare.Corpus)
	}
	assertAll(t, map[string]bool{
		"the title is applied":                 rep.Title == reportTitle,
		"the introduction is applied, trimmed": rep.Introduction == "Why this report exists.",
		"the notes are applied":                len(rep.Notes) == wantNotes,
		"the comparison is applied":            rep.Baseline.Compares == results.CompareVersions,
		"the corpus label is applied":          rep.Corpus.Label == corpusLabel,
		"the corpus ref is applied":            rep.Corpus.Ref == corpusRef,
		"the recorded test count is kept":      rep.Corpus.Tests == keptTests,
		"a missing corpus is created":          bare.Corpus.Label == corpusLabel,
	})
}

func TestReportApplyWithoutBaselineOrCorpus(t *testing.T) {
	r, err := loadReportBody(t, "title: "+reportTitle+"\n")
	if err != nil {
		t.Fatal(err)
	}
	rep := new(results.Report)
	r.Apply(rep)
	if rep.Baseline != nil || rep.Corpus != nil {
		t.Errorf("a report file with neither invented them: %+v, %+v", rep.Baseline, rep.Corpus)
	}
}

func TestTestedVersion(t *testing.T) {
	docker := &Docker{Image: imageNginx, Tag: testedTag}
	cases := map[string]*Target{
		statedVer: {Version: statedVer, Docker: docker},
		testedTag: {Docker: docker},
		unset:     {Proxy: &Proxy{}},
	}
	for want, tg := range cases {
		if got := tg.TestedVersion(); got != want {
			t.Errorf("TestedVersion() = %q, want %q", got, want)
		}
	}
}

func TestTestedOver(t *testing.T) {
	asked := []proto.Proto{proto.H1, proto.H2C, proto.H2}
	if got := (&Target{}).TestedOver(asked); !slices.Equal(got, asked) {
		t.Errorf("a target that names no protocols is tested over %v", got)
	}
	only := &Target{Protocols: []proto.Proto{proto.H2C, proto.H1}}
	if got := only.TestedOver(asked); !slices.Equal(got, []proto.Proto{proto.H1, proto.H2C}) {
		t.Errorf("tested over %v, want the run's order of the target's protocols", got)
	}
	if got := (&Target{Protocols: []proto.Proto{proto.H1}}).TestedOver([]proto.Proto{proto.H2C}); len(got) != none {
		t.Errorf("nothing in common gave %v", got)
	}
}

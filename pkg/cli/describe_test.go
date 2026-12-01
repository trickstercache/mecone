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

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trickstercache/mecone/pkg/results"
)

const (
	argReportFile = "-report-file"
	pubTitle      = "A published report"
	pubHeading    = "# " + pubTitle
	pubIntro      = "Why this report exists."

	correctedIntro = "Why this report exists, said better."
	baseName       = "base.json"
	outDir         = "out"
	pubCorpus      = "the demo tests"
	pubBaseline    = "the run before"
	pubNote        = "a remark about the GET test"
	pubFile        = "report.yaml"
	pubMD          = "out/report.md"
	pubData        = "out/data.yaml"
	pubCSV         = "out/rows.csv"
	notInReport    = "is not part of this report"

	demoTests    = 2
	firstOnly    = 1
	digestLength = 12

	// %[1]s is the suites directory, %[2]s the baseline results and %[3]s the data file to write
	pubTemplate = `
title: A published report
output:
  report: out/report.md
  data: %[3]s
  csv: out/rows.csv
corpus:
  label: the demo tests
  ref: abc1234
  suites_dir: %[1]s
baseline:
  data: %[2]s
  label: the run before
  compares: tests
introduction: |
  Why this report exists.
notes:
  - tests: [basics-get]
    text: a remark about the GET test
  - suites: [demo]
    text: a remark about the demo suite
`
	// %[1]s is the catalog to test
	catalogReport = `
title: A published report
catalog: %[1]s
output:
  data: out/data.json
notes:
  - targets: [static]
    text: a remark about the static target
`
)

// published writes a report file beside a baseline produced by a first, plain run.
func published(t *testing.T, data string) (dir, path string) {
	t.Helper()
	suites := suitesDir(t)
	dir = t.TempDir()
	baseline := filepath.Join(dir, baseName)
	expectCode(t.Context(), t, exitOK, cmdRun, argSuitesDir, suites, argJSON, baseline)
	path = filepath.Join(dir, pubFile)
	if err := os.WriteFile(path, fmt.Appendf(nil, pubTemplate, suites, baseline, data), testFilePerm); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRunWithReportFile(t *testing.T) {
	dir, path := published(t, pubData)
	out := expectCode(t.Context(), t, exitOK, cmdRun, argReportFile, path)
	checkOutput(t, out, []string{pubTitle, "Notes: 2"}, nil)
	md := mustReadFile(t, filepath.Join(dir, pubMD))
	checkOutput(t, md, []string{pubHeading, pubIntro, pubCorpus, "suites as of abc1234", "## Notes", pubNote, unchangedOutcomes}, nil)
	checkOutput(t, mustReadFile(t, filepath.Join(dir, pubCSV)), []string{"basics-get", pubNote}, nil)
	checkDescribed(t, mustReadReport(t, filepath.Join(dir, pubData)))
}

func checkDescribed(t *testing.T, rep *results.Report) {
	t.Helper()
	if rep.Corpus == nil || rep.Build == nil || rep.Baseline == nil {
		t.Fatalf("corpus = %+v, build = %+v, baseline = %+v", rep.Corpus, rep.Build, rep.Baseline)
	}
	assertAll(t, map[string]bool{
		"the title is the report file's":        rep.Title == pubTitle,
		"the introduction is the report file's": rep.Introduction == pubIntro,
		"both notes are kept":                   len(rep.Notes) == demoTests,
		"the corpus counts the tests":           rep.Corpus.Tests == demoTests,
		"the corpus has a digest":               len(rep.Corpus.Digest) == digestLength,
		"the corpus has its label":              rep.Corpus.Label == pubCorpus,
		"the toolchain is recorded":             rep.Build.Go != unset,
		"the baseline has its label":            rep.Baseline.Label == pubBaseline,
		"the baseline says what it compares":    rep.Baseline.Compares == results.CompareTests,
	})
	for _, r := range rep.Runs[firstRun].Results {
		if len(r.Def) != digestLength {
			t.Errorf("%s has definition digest %q", r.ID, r.Def)
		}
	}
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

func TestReportWithReportFile(t *testing.T) {
	dir, path := published(t, "out/data.json")
	expectCode(t.Context(), t, exitOK, cmdRun, argReportFile, path)
	md := filepath.Join(dir, pubMD)
	if err := os.WriteFile(md, nil, testFilePerm); err != nil {
		t.Fatal(err)
	}
	// with no results named, the report file's own data is rendered again, to its own paths
	out := expectCode(t.Context(), t, exitOK, cmdReport, argReportFile, path)
	checkOutput(t, out, []string{pubHeading, pubNote}, nil)
	checkOutput(t, mustReadFile(t, md), []string{pubHeading, unchangedOutcomes}, nil)
	checkProseIsSaved(t, dir, path)
	// results named on the command line take the report file's prose just the same
	out = expectCode(t.Context(), t, exitOK, cmdReport, argReportFile, path, filepath.Join(dir, baseName))
	checkOutput(t, out, []string{pubHeading}, nil)
	expectCode(t.Context(), t, exitUsage, cmdReport, argReportFile, path, "one.json", "two.json")
}

// checkProseIsSaved corrects the report file's wording and renders again: the correction must
// reach the saved results, in whichever format they are kept, and leave the baseline alone.
func checkProseIsSaved(t *testing.T, dir, path string) {
	t.Helper()
	body := strings.Replace(mustReadFile(t, path), pubIntro, correctedIntro, firstOnly)
	if err := os.WriteFile(path, []byte(body), testFilePerm); err != nil {
		t.Fatal(err)
	}
	baseline := filepath.Join(dir, baseName)
	before := mustReadFile(t, baseline)
	expectCode(t.Context(), t, exitOK, cmdReport, argReportFile, path)
	if got := mustReadReport(t, filepath.Join(dir, outDir, "data.json")).Introduction; got != correctedIntro {
		t.Errorf("saved introduction = %q, want %q", got, correctedIntro)
	}
	expectCode(t.Context(), t, exitOK, cmdReport, argReportFile, path, baseline)
	if mustReadFile(t, baseline) != before {
		t.Error("results named on the command line were rewritten")
	}
}

func TestReportSavesProseAsYAML(t *testing.T) {
	dir, path := published(t, pubData)
	expectCode(t.Context(), t, exitOK, cmdRun, argReportFile, path)
	body := strings.Replace(mustReadFile(t, path), pubIntro, correctedIntro, firstOnly)
	if err := os.WriteFile(path, []byte(body), testFilePerm); err != nil {
		t.Fatal(err)
	}
	expectCode(t.Context(), t, exitOK, cmdReport, argReportFile, path)
	if got := mustReadReport(t, filepath.Join(dir, pubData)).Introduction; got != correctedIntro {
		t.Errorf("saved introduction = %q, want %q", got, correctedIntro)
	}
}

func TestRunCatalogWithReportFile(t *testing.T) {
	catalog := writeCatalog(t, catalogTemplate, staticEndpoint(t))
	dir := t.TempDir()
	path := filepath.Join(dir, pubFile)
	if err := os.WriteFile(path, fmt.Appendf(nil, catalogReport, catalog), testFilePerm); err != nil {
		t.Fatal(err)
	}
	out := expectCode(t.Context(), t, exitOK, cmdRun, argReportFile, path, argSuitesDir, suitesDir(t))
	checkOutput(t, out, []string{pubTitle, staticTarget}, nil)
	rep := mustReadReport(t, filepath.Join(dir, outDir, "data.json"))
	if rep.Title != pubTitle || rep.Corpus == nil || rep.Build == nil || len(rep.Runs) != oneRun {
		t.Errorf("report = %+v", rep)
	}
}

func TestReportFileErrors(t *testing.T) {
	dir, path := published(t, pubData)
	missing := filepath.Join(dir, "missing.yaml")
	orphan := filepath.Join(dir, "orphan.yaml")
	body := strings.Replace(mustReadFile(t, path), testGet, "renamed-test", firstOnly)
	if err := os.WriteFile(orphan, []byte(body), testFilePerm); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(dir, "bare.yaml")
	if err := os.WriteFile(bare, []byte("title: "+pubTitle+"\n"), testFilePerm); err != nil {
		t.Fatal(err)
	}
	expectCode(t.Context(), t, exitOK, cmdRun, argReportFile, path)
	runCases(t.Context(), t, []cliCase{
		{name: "run missing report file", args: []string{cmdRun, argReportFile, missing}, code: exitFailure},
		{name: "report missing report file", args: []string{cmdReport, argReportFile, missing}, code: exitFailure},
		{name: "report file names no results", args: []string{cmdReport, argReportFile, bare}, code: exitUsage},
		// a note left behind by a renamed test stops the run before anything is tested
		{name: "run orphaned note", args: []string{cmdRun, argReportFile, orphan}, code: exitFailure},
		{name: "report orphaned note", args: []string{cmdReport, argReportFile, orphan}, code: exitFailure},
		{name: "run missing baseline", args: []string{cmdRun, argSuitesDir, suitesDir(t), argBaseline, missing}, code: exitFailure},
	})
	_, _, stderr := invoke(t.Context(), cmdRun, argReportFile, orphan)
	if !strings.Contains(stderr, notInReport) {
		t.Errorf("the orphaned note was not named: %s", stderr)
	}
}

func TestReportFileOutputDirectoryFailure(t *testing.T) {
	dir, path := published(t, pubData)
	// a file where the output directory should go cannot become one
	if err := os.WriteFile(filepath.Join(dir, outDir), nil, testFilePerm); err != nil {
		t.Fatal(err)
	}
	expectCode(t.Context(), t, exitFailure, cmdRun, argReportFile, path)
}

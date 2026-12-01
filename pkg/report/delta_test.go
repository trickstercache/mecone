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
	"bytes"
	"encoding/csv"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/trickstercache/mecone/pkg/results"
	"github.com/trickstercache/mecone/pkg/testdef"
)

const (
	labelAlpha    = "Alpha Proxy"
	headingAlpha  = labelAlpha + " " + versionNew
	versionNew    = "2.0.0"
	versionOld    = "1.9.0"
	imageAlpha    = "example/alpha"
	tagNew        = "2.0.0-alpine"
	digestNew     = "sha256:new"
	digestOld     = "sha256:old"
	targetNewcome = "newcomer"
	suiteLegacy   = "legacy"
	suiteAdded    = "added"
	baseLabel     = "last quarter"
	reportHeading = "A quarterly report"
	introText     = "Why this report exists."
	corpusName    = "last quarter's tests"
	corpusRev     = "abc1234"
	corpusSum     = "0123456789ab"
	goToolchain   = "go1.27.4"
	goModule      = "1.26.8"
	defOne        = "aaaaaaaaaaaa"
	defTwo        = "bbbbbbbbbbbb"

	noteOnTest   = "a remark about test b"
	noteOnSuite  = "a remark about the caching suite"
	noteOnTarget = "a remark about alpha as a whole"
	noteOnBravo  = "a remark about test b on bravo only"

	// the baseline fails the MUST the sample passes: (0+4+0)/(20+4+1)
	wantBaseScore = 16
	wantPercent   = 250.0
	noteColumn    = "note"
	warningLead   = "Warning:"

	// with one more passing MUST on each side, alpha scores (20+4+0)/(30+4+1) = 68 against a
	// baseline of (10+4+0)/(30+4+1) = 40
	wantTargetChange = 28
	wantGeneral      = 2
	wantCorpus       = 9
	headerRows       = 1

	notedTest    = "b"
	notesHeading = "## Notes"
	sinceHeading = "## Changes since"
)

func labeled(run *results.Run, version, digest string) *results.Run {
	run.Label, run.Version, run.Image, run.Tag, run.Digest = labelAlpha, version, imageAlpha, tagNew, digest
	return run
}

func withResult(run *results.Run, id, suite string) *results.Run {
	run.Results = append(run.Results, results.Result{
		ID: id, Suite: suite, Level: string(testdef.LevelMust), ClientProto: protoH1, Outcome: results.Pass,
	})
	return run
}

func stamped(rep *results.Report, def string) *results.Report {
	for _, run := range rep.Runs {
		for i := range run.Results {
			run.Results[i].Def = def
		}
	}
	return rep
}

// compared is a report against its baseline in which a target changed version, gained a suite
// and lost one, a second target is new, and a third could not be tested either time.
func compared() (rep, baseline *results.Report) {
	newcomer := sampleRun()
	newcomer.Name, newcomer.Target = targetNewcome, urlCharlie
	rep = report(withResult(labeled(sampleRun(), versionNew, digestNew), "n", suiteAdded), newcomer, erroredRun())
	rep.Baseline = &results.Baseline{Label: baseLabel, Compares: results.CompareVersions}
	baseline = report(withResult(labeled(baselineRun(), versionOld, digestOld), "l", suiteLegacy), erroredRun())
	return rep, baseline
}

func findDelta(t *testing.T, rows []Delta, target, suite string) Delta {
	t.Helper()
	i := slices.IndexFunc(rows, func(d Delta) bool { return d.Target == target && d.Suite == suite })
	if i < none {
		t.Fatalf("no row for target %q suite %q in %+v", target, suite, rows)
	}
	return rows[i]
}

func TestDeltasTargetRow(t *testing.T) {
	rows := Deltas(compared())
	d := findDelta(t, rows, labelAlpha, unset)
	if d.Version != versionNew || d.PreviousVersion != versionOld || d.New {
		t.Errorf("target row = %+v", d)
	}
	if change, ok := d.Change(); !ok || change != wantTargetChange {
		t.Errorf("change = %d, %v", change, ok)
	}
	if rows[first].Target != labelAlpha || rows[first].Suite != unset {
		t.Errorf("the highest score does not lead the table: %+v", rows[first])
	}
}

func TestDeltasSuiteRows(t *testing.T) {
	rows := Deltas(compared())
	if d := findDelta(t, rows, labelAlpha, suiteAdded); !d.New || d.changeCell() != newCell || d.percentCell() != noCell {
		t.Errorf("a suite the baseline lacks = %+v", d)
	}
	if d := findDelta(t, rows, labelAlpha, suiteLegacy); d.Score != nil || d.PreviousScore == nil || d.changeCell() != noCell {
		t.Errorf("a suite only the baseline has = %+v", d)
	}
	if d := findDelta(t, rows, labelAlpha, suiteRanges); d.changeCell() != zeroCell || d.percentCell() != noCell {
		// ranges scores 0 on both sides, so its change is 0 and its share of 0 is undefined
		t.Errorf("an unchanged suite scoring zero = %+v (%s, %s)", d, d.changeCell(), d.percentCell())
	}
}

func TestDeltasNewAndUntestedTargets(t *testing.T) {
	rows := Deltas(compared())
	if d := findDelta(t, rows, targetNewcome, unset); !d.New || d.PreviousScore != nil || d.changeCell() != newCell {
		t.Errorf("a target the baseline lacks = %+v", d)
	}
	d := findDelta(t, rows, targetBravo, unset)
	if d.Score != nil || d.PreviousScore != nil || d.changeCell() != noCell || scoreCell(d.Score) != noCell {
		t.Errorf("a target that was never tested = %+v", d)
	}
}

func TestDeltaCells(t *testing.T) {
	now, was := wantAlphaScore, wantBaseScore
	d := Delta{Score: &now, PreviousScore: &was}
	if p, ok := d.Percent(); !ok || p != wantPercent {
		t.Errorf("percent = %v, %v", p, ok)
	}
	fell := Delta{Score: &was, PreviousScore: &now}
	same := Delta{Score: &now, PreviousScore: &now}
	cells := map[string]string{
		d.changeCell():     "+40",
		d.percentCell():    "+250.0%",
		scoreCell(d.Score): "56",
		fell.changeCell():  "-40",
		fell.percentCell(): "-71.4%",
		same.changeCell():  zeroCell,
		same.percentCell(): zeroPercentCell,
	}
	for got, want := range cells {
		if got != want {
			t.Errorf("cell = %q, want %q", got, want)
		}
	}
}

func TestHeadingAndTargetName(t *testing.T) {
	run := labeled(sampleRun(), versionNew, digestNew)
	if got := heading(run); got != labelAlpha+" "+versionNew {
		t.Errorf("heading = %q", got)
	}
	run.Version = unset
	if heading(run) != labelAlpha || targetName(sampleRun()) != targetAlpha {
		t.Errorf("heading = %q, name = %q", heading(run), targetName(sampleRun()))
	}
}

type differCase struct {
	name     string
	rep      *results.Report
	baseline *results.Report
	want     []string
	absent   []string
}

func differCases() []differCase {
	rep, baseline := compared()
	sameCorpus := stamped(report(sampleRun()), defOne)
	changed := stamped(report(sampleRun()), defTwo)
	changed.Baseline = &results.Baseline{Compares: results.CompareVersions}
	moreProtos := report(sampleRun())
	moreProtos.Runs[first].Protocols = []string{protoH2C, protoH1}
	drifted := report(labeled(sampleRun(), versionOld, digestNew))
	drifted.Baseline = &results.Baseline{Compares: results.CompareTests}
	return []differCase{
		{
			"versions and tests", rep, baseline,
			[]string{
				"Tests: 9 to 9 (1 added, 0 changed, 1 removed).", "Client protocols: h1, unchanged.",
				"changed for 1 of 3 targets", "Warning: this comparison is meant to show product changes only",
			},
			nil,
		},
		{"nothing differs", sameCorpus, stamped(report(sampleRun()), defOne), []string{"Tests: 8, unchanged.", "Product versions: unchanged."}, []string{warningLead}},
		{"unfingerprinted", report(sampleRun()), report(sampleRun()), []string{"the same test IDs as the baseline"}, []string{warningLead}},
		{"changed definitions", changed, stamped(report(sampleRun()), defOne), []string{"(0 added, 8 changed, 0 removed)", warningLead}, nil},
		{"more protocols", moreProtos, report(sampleRun()), []string{"Client protocols: h1 to h1, h2c."}, nil},
		{
			"image drift", drifted, report(labeled(sampleRun(), versionOld, digestOld)),
			[]string{"Product versions: unchanged.", "unchanged version is different for " + labelAlpha, "meant to show test changes only"},
			nil,
		},
	}
}

func TestDifferences(t *testing.T) {
	for _, tc := range differCases() {
		t.Run(tc.name, func(t *testing.T) {
			out := strings.Join(Differences(tc.rep, tc.baseline), "\n")
			mustContain(t, out, tc.want...)
			mustNotContain(t, out, tc.absent...)
		})
	}
}

func TestBaselineLabel(t *testing.T) {
	rep, baseline := compared()
	if got := baselineLabel(rep, baseline); got != baseLabel {
		t.Errorf("label = %q", got)
	}
	rep.Baseline = nil
	if got := baselineLabel(rep, baseline); got != "the baseline of 2026-09-11" {
		t.Errorf("label without one = %q", got)
	}
}

func sampleNotes() []results.Note {
	return []results.Note{
		{Tests: []string{notedTest}, Text: noteOnTest},
		{Suites: []string{suiteCaching}, Text: noteOnSuite},
		{Targets: []string{targetAlpha}, Text: noteOnTarget},
		{Tests: []string{notedTest}, Targets: []string{targetBravo}, Text: noteOnBravo},
	}
}

func TestNotesLookup(t *testing.T) {
	ns := notes(sampleNotes())
	lookups := map[string][]string{
		noteOnTest:                     ns.forTest(targetAlpha, notedTest),
		noteOnTest + "|" + noteOnBravo: ns.forTest(targetBravo, notedTest),
		noteOnSuite:                    ns.forSuite(targetAlpha, suiteCaching),
		noteOnTarget:                   ns.forTarget(targetAlpha),
	}
	for want, got := range lookups {
		if strings.Join(got, "|") != want {
			t.Errorf("notes = %v, want %q", got, want)
		}
	}
	if len(ns.forTarget(targetBravo))+len(ns.forTest(targetAlpha, "a"))+len(ns.forSuite(targetAlpha, suiteRanges)) != none {
		t.Error("a note was attached to something it does not name")
	}
	if got := len(ns.general()); got != wantGeneral {
		t.Errorf("%d general notes, want %d", got, wantGeneral)
	}
	if got := ns.scoped(targetBravo); len(got) != headerRows || got[first].Text != noteOnBravo || len(ns.scoped(targetAlpha)) != none {
		t.Errorf("notes scoped to bravo = %v, to alpha = %v", got, ns.scoped(targetAlpha))
	}
}

func TestNoteText(t *testing.T) {
	texts := map[string]string{
		subject(results.Note{Tests: []string{notedTest}, Suites: []string{suiteCaching}}): "`b`, suite `caching`",
		testID("b [h1]"):          notedTest,
		oneLine(" two\n  lines "): "two lines",
	}
	for got, want := range texts {
		if got != want {
			t.Errorf("text = %q, want %q", got, want)
		}
	}
}

// described is the compared report with everything a report file and a build can add to it.
func described() (rep, baseline *results.Report) {
	rep, baseline = compared()
	rep.Title, rep.Introduction, rep.Notes = reportHeading, introText, sampleNotes()
	rep.Build = &results.Build{Go: goToolchain, Module: goModule}
	rep.Corpus = &results.Corpus{Label: corpusName, Ref: corpusRev, Tests: wantCorpus, Digest: corpusSum}
	return rep, baseline
}

func TestMarkdownDescribedReport(t *testing.T) {
	out := markdownOf(t, noticed(first2(described())), second2(described()))
	mustContain(t, out,
		"# "+reportHeading, introText,
		"- Tool: mecone test (built with go1.27.4, module go 1.26.8)",
		"- Tests: 9 (last quarter's tests, suites as of abc1234, fingerprint 0123456789ab)",
		"| "+labelAlpha+" 2.0.0 | ",
		sinceHeading+" "+baseLabel,
		"| Target | Suite | Version | Score | Previous version | Previous score | Change | Change % |",
		"| "+labelAlpha+" | - | 2.0.0 | ",
		"|  | caching | - | ",
		notesHeading, "- `b`: "+noteOnTest, "- suite `caching`: "+noteOnSuite,
		"## "+headingAlpha, "- Image: example/alpha:2.0.0-alpine@sha256:new",
		"> **Note:** "+noteOnTarget, "- Note on `caching`: "+noteOnSuite,
		"- Note on `b`: "+noteOnBravo,
		"  - Note: "+noteOnTest,
	)
	// the notice sits with the scores it qualifies, ahead of the comparison
	mustPrecede(t, out, "> **Note:** "+sampleNotice, sinceHeading)
	mustPrecede(t, out, sinceHeading, notesHeading)
	// a note scoped to one target is not listed among the general ones
	mustNotContain(t, before(t, out, "## "+headingAlpha), noteOnTarget, noteOnBravo)
}

func first2(rep, _ *results.Report) *results.Report {
	return rep
}

func second2(_, baseline *results.Report) *results.Report {
	return baseline
}

func TestMarkdownBuildAndCorpusVariants(t *testing.T) {
	rep := report(sampleRun())
	rep.Build, rep.Corpus = &results.Build{Go: goToolchain}, &results.Corpus{Tests: wantCorpus}
	out := markdownOf(t, rep, nil)
	mustContain(t, out, "- Tool: mecone test (built with go1.27.4)\n", "- Tests: 9\n")
	rep.Build = new(results.Build)
	mustContain(t, markdownOf(t, rep, nil), "- Tool: mecone test\n")
	// a single target lists its notes and changed outcomes, with the note beside the change
	rep.Notes = []results.Note{{Tests: []string{"a"}, Text: noteOnTest}}
	out = markdownOf(t, rep, report(baselineRun()))
	mustContain(t, out, notesHeading, "- `a [h1]`: fail -> pass\n  - Note: "+noteOnTest)
	mustNotContain(t, out, sinceHeading)
}

func TestTextDescribedReport(t *testing.T) {
	rep, baseline := described()
	out := textOf(t, rep, baseline)
	mustContain(t, out, reportHeading, "Changes since "+baseLabel, "Previous version", headingAlpha,
		"Notes: 4, printed in the Markdown report.")
	// the terminal summary keeps to one row per target
	mustNotContain(t, out, suiteLegacy)
	mustNotContain(t, textOf(t, rep, nil), "Changes since")
}

func TestJSONDescribedReport(t *testing.T) {
	rep, baseline := described()
	var buf bytes.Buffer
	if err := JSON(&buf, rep, baseline); err != nil {
		t.Fatal(err)
	}
	mustContain(t, buf.String(), `"title": "`+reportHeading+`"`, `"score_changes": [`, `"differences": [`,
		`"previous_version": "1.9.0"`, `"label": "`+labelAlpha+`"`, `"digest": "sha256:new"`, `"compares": "versions"`,
		`"go": "go1.27.4"`, strconv.Quote("text")+": "+strconv.Quote(noteOnTest))
	buf.Reset()
	if err := JSON(&buf, rep, nil); err != nil {
		t.Fatal(err)
	}
	mustNotContain(t, buf.String(), "score_changes", "differences")
}

func TestCSVCarriesTestNotes(t *testing.T) {
	rep := report(sampleRun())
	rep.Notes = sampleNotes()
	var buf bytes.Buffer
	if err := CSV(&buf, rep); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if rows[first][colNote] != noteColumn {
		t.Fatalf("header = %v", rows[first])
	}
	// only the noted test's rows carry a note
	want := map[string]string{notedTest: noteOnTest}
	for _, row := range rows[headerRows:] {
		if row[colNote] != want[row[colTest]] {
			t.Errorf("note on %s = %q, want %q", row[colTest], row[colNote], want[row[colTest]])
		}
	}
}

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
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/trickstercache/mecone/pkg/results"
	"github.com/trickstercache/mecone/pkg/testdef"
)

const (
	defaultTitle = "Mecone results"
	tableRule    = "|---|---|---|---|---|---|---|---|\n"
	suiteHeader  = "| Suite | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |\n" + tableRule
	targetTable  = "| Target | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |\n" + tableRule
	tableRow     = "| %s | %s | %s | %s | %s | %d | %d | %d |\n"
	deltaHeader  = "| Target | Suite | Version | Score | Previous version | Previous score | Change | Change % |\n" + tableRule
	deltaRow     = "| %s | %s | %s | %s | %s | %s | %s | %s |\n"

	notTested  = "not tested"
	section    = "##"
	subsection = "###"
	blankLine  = '\n'
	noteItem   = "  - Note: %s\n"
	noteQuote  = "> **Note:** %s\n"
)

// view is what rendering one target needs beyond the target itself: where to find its baseline
// run, and the remarks that belong beside its tests and suites.
type view struct {
	base  baselines
	notes notes
}

// Markdown renders the report, and each target's changes from baseline when one is given.
func Markdown(w io.Writer, rep, baseline *results.Report) error {
	v := view{base: newBaselines(rep, baseline), notes: notes(rep.Notes)}
	b := appendReportInfo(nil, rep)
	b = appendIntroduction(b, rep.Introduction)
	if len(rep.Runs) == singleRun {
		// one target has no table of targets, so its changes are listed in its own section only
		b = appendGeneralNotes(b, v.notes)
		b = appendRunBody(b, rep.Runs[first], v, section)
		b = appendMarkdownNotice(b, rep.Notice)
	} else {
		b = appendTargetTable(b, rep.Runs)
		b = appendMarkdownNotice(b, rep.Notice)
		b = appendComparison(b, rep, baseline)
		b = appendGeneralNotes(b, v.notes)
		for _, run := range rep.Runs {
			b = appendTargetSection(b, run, v)
		}
	}
	_, err := w.Write(b)
	return err
}

func appendMarkdownNotice(b []byte, notice string) []byte {
	if notice == unset {
		return b
	}
	return fmt.Appendf(b, noteQuote+"\n", notice)
}

func appendIntroduction(b []byte, intro string) []byte {
	if intro == unset {
		return b
	}
	return fmt.Appendf(b, "%s\n\n", strings.TrimSpace(intro))
}

func appendReportInfo(b []byte, rep *results.Report) []byte {
	b = fmt.Appendf(b, "# %s\n\n", cmp.Or(rep.Title, defaultTitle))
	if len(rep.Runs) == singleRun {
		b = appendTargetInfo(b, rep.Runs[first])
	} else {
		b = fmt.Appendf(b, "- Targets: %d\n", len(rep.Runs))
	}
	b = fmt.Appendf(b, "- Tool: %s %s%s\n", rep.Tool, rep.Version, buildSuffix(rep.Build))
	b = appendCorpusInfo(b, rep.Corpus)
	return fmt.Appendf(b, "- Finished: %s\n\n", rep.Finished.Format(time.RFC3339))
}

// buildSuffix says how the binary was built, when the report recorded it.
func buildSuffix(build *results.Build) string {
	switch {
	case build == nil || build.Go == unset:
		return unset
	case build.Module == unset:
		return " (built with " + build.Go + ")"
	default:
		return " (built with " + build.Go + ", module go " + build.Module + ")"
	}
}

func appendCorpusInfo(b []byte, c *results.Corpus) []byte {
	if c == nil {
		return b
	}
	b = fmt.Appendf(b, "- Tests: %d", c.Tests)
	if detail := corpusDetail(c); detail != unset {
		b = fmt.Appendf(b, " (%s)", detail)
	}
	return append(b, blankLine)
}

func corpusDetail(c *results.Corpus) string {
	var parts []string
	if c.Label != unset {
		parts = append(parts, c.Label)
	}
	if c.Ref != unset {
		parts = append(parts, "suites as of "+c.Ref)
	}
	if c.Digest != unset {
		parts = append(parts, "fingerprint "+c.Digest)
	}
	return strings.Join(parts, listSep)
}

func appendTargetInfo(b []byte, run *results.Run) []byte {
	b = fmt.Appendf(b, "- Target: %s\n", run.Target)
	if run.Image != unset {
		b = fmt.Appendf(b, "- Image: %s\n", imageRef(run))
	}
	return fmt.Appendf(b, "- Client protocols: %s\n", strings.Join(run.Protocols, ", "))
}

// imageRef writes the image a target ran the way docker would be asked for exactly that image.
func imageRef(run *results.Run) string {
	ref := run.Image
	if run.Tag != unset {
		ref += ":" + run.Tag
	}
	if run.Digest != unset {
		ref += "@" + run.Digest
	}
	return ref
}

// appendComparison leads a compared report with what differs from its baseline and how each
// target's score moved.
func appendComparison(b []byte, rep, baseline *results.Report) []byte {
	if baseline == nil {
		return b
	}
	b = fmt.Appendf(b, "%s Changes since %s\n\n", section, baselineLabel(rep, baseline))
	for _, line := range Differences(rep, baseline) {
		b = fmt.Appendf(b, "- %s\n", line)
	}
	b = append(b, blankLine)
	b = append(b, deltaHeader...)
	for _, d := range Deltas(rep, baseline) {
		b = appendDeltaRow(b, d)
	}
	return append(b, blankLine)
}

func appendDeltaRow(b []byte, d Delta) []byte {
	if d.Suite != unset {
		return fmt.Appendf(b, deltaRow, unset, d.Suite, noCell, scoreCell(d.Score), noCell,
			scoreCell(d.PreviousScore), d.changeCell(), d.percentCell())
	}
	return fmt.Appendf(b, deltaRow, d.Target, noCell, cmp.Or(d.Version, noCell), scoreCell(d.Score),
		cmp.Or(d.PreviousVersion, noCell), scoreCell(d.PreviousScore), d.changeCell(), d.percentCell())
}

// appendGeneralNotes lists, once, the notes that hold for every target.
func appendGeneralNotes(b []byte, ns notes) []byte {
	general := ns.general()
	if len(general) == none {
		return b
	}
	b = fmt.Appendf(b, "%s Notes\n\n", section)
	for _, n := range general {
		b = fmt.Appendf(b, "- %s: %s\n", subject(n), oneLine(n.Text))
	}
	return append(b, blankLine)
}

func appendTargetSection(b []byte, run *results.Run, v view) []byte {
	b = fmt.Appendf(b, "%s %s\n\n", section, heading(run))
	b = appendTargetInfo(b, run)
	b = append(b, blankLine)
	return appendRunBody(b, run, v, subsection)
}

func appendRunBody(b []byte, run *results.Run, v view, heading string) []byte {
	b = appendTargetNotes(b, v.notes.forTarget(run.Name))
	b = appendScopedNotes(b, v.notes.scoped(run.Name))
	b = appendNote(b, run)
	if len(run.Results) == none {
		return b
	}
	overall, suites := Summarize(run)
	b = appendScores(b, append([]Summary{overall}, suites...))
	b = appendSuiteNotes(b, run, suites, v.notes)
	b = appendFindings(b, run, v.notes, heading)
	if prev := v.base.find(run); prev != nil {
		b = appendChanges(b, run, Compare(prev, run), v.notes, heading)
	}
	return b
}

func appendTargetNotes(b []byte, texts []string) []byte {
	for _, text := range texts {
		b = fmt.Appendf(b, noteQuote+"\n", oneLine(text))
	}
	return b
}

func appendScopedNotes(b []byte, scoped []results.Note) []byte {
	if len(scoped) == none {
		return b
	}
	for _, n := range scoped {
		b = fmt.Appendf(b, "- Note on %s: %s\n", subject(n), oneLine(n.Text))
	}
	return append(b, blankLine)
}

func appendNote(b []byte, run *results.Run) []byte {
	if note := runNote(run); note != unset {
		return fmt.Appendf(b, "%s\n\n", note)
	}
	return b
}

func appendTargetTable(b []byte, runs []*results.Run) []byte {
	b = append(b, targetTable...)
	for _, run := range byScoreDesc(runs) {
		overall, _ := Summarize(run)
		b = fmt.Appendf(b, tableRow, heading(run), targetScore(run, overall), overall.Must,
			overall.Should, overall.May, overall.Inconclusive, overall.Skipped, overall.Errors)
	}
	return append(b, blankLine)
}

func targetScore(run *results.Run, overall Summary) string {
	if run.Error != "" {
		return notTested
	}
	return overall.String()
}

func appendScores(b []byte, scores []Summary) []byte {
	b = append(b, suiteHeader...)
	for _, s := range scores {
		b = fmt.Appendf(b, tableRow, s.Name, s.String(), s.Must, s.Should, s.May,
			s.Inconclusive, s.Skipped, s.Errors)
	}
	return append(b, blankLine)
}

// appendSuiteNotes puts the remarks about a target's suites under its score table.
func appendSuiteNotes(b []byte, run *results.Run, suites []Summary, ns notes) []byte {
	start := len(b)
	for _, s := range suites {
		for _, text := range ns.forSuite(run.Name, s.Name) {
			b = fmt.Appendf(b, "- Note on `%s`: %s\n", s.Name, oneLine(text))
		}
	}
	if len(b) == start {
		return b
	}
	return append(b, blankLine)
}

func appendFindings(b []byte, run *results.Run, ns notes, heading string) []byte {
	findings := slices.DeleteFunc(slices.Clone(run.Results), func(r results.Result) bool {
		return !isFinding(r.Outcome)
	})
	if len(findings) == none {
		return b
	}
	b = fmt.Appendf(b, "%s Findings\n\n", heading)
	for _, r := range findings {
		refs := markdownRefs(r.Refs)
		if refs != "" {
			refs = " — " + refs
		}
		b = fmt.Appendf(b, "- `%s` [%s] %s, %s%s: %s\n", r.ID, r.ClientProto,
			strings.ToUpper(r.Level), r.Outcome, refs, strings.Join(r.Messages, "; "))
		b = appendTestNotes(b, ns.forTest(run.Name, r.ID))
	}
	return append(b, blankLine)
}

func appendTestNotes(b []byte, texts []string) []byte {
	for _, text := range texts {
		b = fmt.Appendf(b, noteItem, oneLine(text))
	}
	return b
}

func markdownRefs(refs []testdef.Ref) string {
	links := make([]string, len(refs))
	for i, ref := range refs {
		links[i] = fmt.Sprintf("[%s](%s)", ref, ref.URL())
	}
	return strings.Join(links, ", ")
}

func isFinding(o results.Outcome) bool {
	return o == results.Fail || o == results.Error || o == results.Inconclusive
}

func appendChanges(b []byte, run *results.Run, changes []Change, ns notes, heading string) []byte {
	b = fmt.Appendf(b, "%s Changes from baseline\n\n", heading)
	if len(changes) == none {
		return append(b, "No outcomes changed.\n\n"...)
	}
	for _, c := range changes {
		b = fmt.Appendf(b, "- `%s`: %s -> %s\n", c.Key, c.From, c.To)
		b = appendTestNotes(b, ns.forTest(run.Name, testID(c.Key)))
	}
	return append(b, blankLine)
}

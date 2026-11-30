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
	"slices"
	"strconv"

	"github.com/trickstercache/mecone/pkg/results"
)

const (
	noCell  = "-"
	newCell = "new"
	// an unchanged score is written without a sign, so a column of them reads as "nothing moved"
	zeroCell        = "0"
	zeroPercentCell = "0.0%"
)

// Delta is one row of the score-change table: a target as a whole when Suite is empty, otherwise
// one of its suites. A nil score means that side has nothing scored.
type Delta struct {
	Target          string `json:"target"`
	Suite           string `json:"suite,omitempty"`
	Version         string `json:"version,omitempty"`
	PreviousVersion string `json:"previous_version,omitempty"`
	Score           *int   `json:"score"`
	PreviousScore   *int   `json:"previous_score"`
	// New marks a target or suite the baseline does not have.
	New bool `json:"new,omitempty"`
}

// Change is the signed difference in score, when both sides have one.
func (d Delta) Change() (int, bool) {
	if d.Score == nil || d.PreviousScore == nil {
		return none, false
	}
	return *d.Score - *d.PreviousScore, true
}

// Percent is the change as a share of the previous score, when that share is defined.
func (d Delta) Percent() (float64, bool) {
	change, ok := d.Change()
	if !ok || *d.PreviousScore == none {
		return none, false
	}
	return percent * float64(change) / float64(*d.PreviousScore), true
}

func (d Delta) changeCell() string {
	change, ok := d.Change()
	switch {
	case ok && change == none:
		return zeroCell
	case ok:
		return fmt.Sprintf("%+d", change)
	case d.New:
		return newCell
	default:
		return noCell
	}
}

func (d Delta) percentCell() string {
	p, ok := d.Percent()
	switch {
	case !ok:
		return noCell
	case p == none:
		return zeroPercentCell
	default:
		return fmt.Sprintf("%+.1f%%", p)
	}
}

func scoreCell(score *int) string {
	if score == nil {
		return noCell
	}
	return strconv.Itoa(*score)
}

func scoreOrNil(s Summary) *int {
	if !s.Scored() {
		return nil
	}
	score := s.Score()
	return &score
}

// Deltas pairs every target with its baseline run and returns the rows of the score-change
// table: targets by score, highest first, each followed by its suites. Both sides are scored
// here, by the same code, rather than read from anything stored.
func Deltas(rep, baseline *results.Report) []Delta {
	base := newBaselines(rep, baseline)
	var rows []Delta
	for _, run := range byScoreDesc(rep.Runs) {
		rows = append(rows, runDeltas(run, base.find(run))...)
	}
	return rows
}

func runDeltas(run, prev *results.Run) []Delta {
	overall, suites := Summarize(run)
	target := Delta{Target: targetName(run), Version: run.Version, Score: scoreOrNil(overall), New: prev == nil}
	var prevSuites []Summary
	if prev != nil {
		var prevOverall Summary
		prevOverall, prevSuites = Summarize(prev)
		target.PreviousVersion, target.PreviousScore = prev.Version, scoreOrNil(prevOverall)
	}
	rows := []Delta{target}
	for _, s := range suites {
		rows = append(rows, suiteDelta(target, s, prevSuites))
	}
	return append(rows, removedSuites(target, suites, prevSuites)...)
}

func suiteDelta(target Delta, s Summary, prevSuites []Summary) Delta {
	d := Delta{Target: target.Target, Suite: s.Name, Score: scoreOrNil(s)}
	i := slices.IndexFunc(prevSuites, func(p Summary) bool { return p.Name == s.Name })
	if i < none {
		d.New = true
		return d
	}
	d.PreviousScore = scoreOrNil(prevSuites[i])
	return d
}

// removedSuites lists the suites the baseline scored that this run no longer has.
func removedSuites(target Delta, suites, prevSuites []Summary) []Delta {
	var rows []Delta
	for _, p := range prevSuites {
		if !slices.ContainsFunc(suites, func(s Summary) bool { return s.Name == p.Name }) {
			rows = append(rows, Delta{Target: target.Target, Suite: p.Name, PreviousScore: scoreOrNil(p)})
		}
	}
	return rows
}

// targetName is what a report calls a target in a table: its label, or failing that its name.
func targetName(run *results.Run) string {
	return cmp.Or(run.Label, runLabel(run))
}

// heading is what a report calls a target above its own section: its label and version together.
func heading(run *results.Run) string {
	if run.Label == unset || run.Version == unset {
		return targetName(run)
	}
	return run.Label + " " + run.Version
}

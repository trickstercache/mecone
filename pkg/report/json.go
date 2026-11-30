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
	"encoding/json"
	"io"
	"time"

	"github.com/trickstercache/mecone/pkg/results"
)

const jsonIndent = "  "

type targetSummary struct {
	Name      string    `json:"name"`
	Label     string    `json:"label,omitempty"`
	Version   string    `json:"version,omitempty"`
	Image     string    `json:"image,omitempty"`
	Tag       string    `json:"tag,omitempty"`
	Digest    string    `json:"digest,omitempty"`
	Target    string    `json:"target"`
	Protocols []string  `json:"protocols,omitempty"`
	Error     string    `json:"error,omitempty"`
	Overall   Summary   `json:"overall"`
	Suites    []Summary `json:"suites,omitempty"`
	Changes   []Change  `json:"changes,omitempty"`
}

type reportSummary struct {
	Tool     string            `json:"tool"`
	Version  string            `json:"version"`
	Build    *results.Build    `json:"build,omitempty"`
	Started  time.Time         `json:"started"`
	Finished time.Time         `json:"finished"`
	Title    string            `json:"title,omitempty"`
	Notice   string            `json:"notice,omitempty"`
	Corpus   *results.Corpus   `json:"corpus,omitempty"`
	Baseline *results.Baseline `json:"baseline,omitempty"`
	// Differences and ScoreChanges describe the report against its baseline, when it has one.
	Differences  []string        `json:"differences,omitempty"`
	ScoreChanges []Delta         `json:"score_changes,omitempty"`
	Notes        []results.Note  `json:"notes,omitempty"`
	Targets      []targetSummary `json:"targets"`
}

// JSON renders the report's scores, and each target's changes from baseline when one is given.
func JSON(w io.Writer, rep, baseline *results.Report) error {
	s := reportSummary{
		Tool:     rep.Tool,
		Version:  rep.Version,
		Started:  rep.Started,
		Build:    rep.Build,
		Finished: rep.Finished,
		Title:    rep.Title,
		Notice:   rep.Notice,
		Corpus:   rep.Corpus,
		Baseline: rep.Baseline,
		Notes:    rep.Notes,
		Targets:  make([]targetSummary, none, len(rep.Runs)),
	}
	if baseline != nil {
		s.Differences, s.ScoreChanges = Differences(rep, baseline), Deltas(rep, baseline)
	}
	base := newBaselines(rep, baseline)
	for _, run := range rep.Runs {
		s.Targets = append(s.Targets, summarizeTarget(run, base))
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", jsonIndent)
	return enc.Encode(s)
}

func summarizeTarget(run *results.Run, base baselines) targetSummary {
	overall, suites := Summarize(run)
	t := targetSummary{
		Name:      runLabel(run),
		Label:     run.Label,
		Version:   run.Version,
		Image:     run.Image,
		Tag:       run.Tag,
		Digest:    run.Digest,
		Target:    run.Target,
		Protocols: run.Protocols,
		Error:     run.Error,
		Overall:   overall,
		Suites:    suites,
	}
	if prev := base.find(run); prev != nil {
		t.Changes = Compare(prev, run)
	}
	return t
}

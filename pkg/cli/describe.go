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
	"cmp"
	"os"
	"path/filepath"
	"slices"

	"github.com/trickstercache/mecone/pkg/appinfo"
	"github.com/trickstercache/mecone/pkg/config"
	"github.com/trickstercache/mecone/pkg/corpus"
	"github.com/trickstercache/mecone/pkg/results"
	"github.com/trickstercache/mecone/pkg/testdef"
)

func loadReportFile(path string) (*config.ReportFile, error) {
	if path == unset {
		return nil, nil
	}
	return config.LoadReport(path)
}

// adoptReportFile reads the -report-file, if any, and takes from it every path the command line
// left alone. Settings it supplies are marked as set, so the catalog file cannot override them.
func (c *clientFlags) adoptReportFile(set map[string]bool) error {
	rf, err := loadReportFile(c.reportFile)
	if err != nil || rf == nil {
		return err
	}
	if err := makeOutputDirs(rf); err != nil {
		return err
	}
	c.report = rf
	c.config = cmp.Or(c.config, rf.Path(rf.Catalog))
	c.baseline = cmp.Or(c.baseline, rf.Path(rf.Baseline.Data))
	c.mdPath = cmp.Or(c.mdPath, rf.Path(rf.Output.Report))
	c.csvPath = cmp.Or(c.csvPath, rf.Path(rf.Output.CSV))
	c.adoptData(rf.Path(rf.Output.Data))
	if !set[flagSuitesDir] && rf.Corpus.SuitesDir != unset {
		c.suitesDir, set[flagSuitesDir] = rf.Path(rf.Corpus.SuitesDir), true
	}
	return nil
}

// makeOutputDirs creates the directories a report file writes into, which the first run of a new
// report may not have yet. Paths given by flags are left alone: a mistyped one should fail.
func makeOutputDirs(rf *config.ReportFile) error {
	for _, p := range []string{rf.Output.Report, rf.Output.Data, rf.Output.CSV} {
		if p == unset {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(rf.Path(p)), dirPerm); err != nil {
			return err
		}
	}
	return nil
}

// adoptData sends the full results to the report file's data path, in the format its extension
// names, unless a flag already asked for them somewhere.
func (c *clientFlags) adoptData(path string) {
	switch {
	case path == unset || c.jsonPath != unset || c.yamlPath != unset:
	case results.IsYAMLPath(path):
		c.yamlPath = path
	default:
		c.jsonPath = path
	}
}

// checkScope confirms, before anything runs, that every note in the report file names something
// the run will contain.
func (c *clientFlags) checkScope(tests []*testdef.Test, cfg *config.Config) error {
	if c.report == nil {
		return nil
	}
	s := config.Scope{}
	for _, t := range tests {
		s.Tests = append(s.Tests, t.ID)
		if !slices.Contains(s.Suites, t.Suite) {
			s.Suites = append(s.Suites, t.Suite)
		}
	}
	if cfg != nil {
		for _, t := range cfg.Targets {
			s.Targets = append(s.Targets, t.Name)
		}
	}
	return c.report.CheckScope(s)
}

// describe records how a report was made: the binary, the tests it ran with a digest of each,
// and the prose its report file supplies.
func (c *clientFlags) describe(rep *results.Report, tests []*testdef.Test) error {
	fp, err := corpus.Identify(tests)
	if err != nil {
		return err
	}
	rep.Build = &results.Build{Go: appinfo.Toolchain(), Module: appinfo.ModuleGo}
	rep.Corpus = &results.Corpus{Tests: len(tests), Digest: fp.Digest}
	for _, run := range rep.Runs {
		for i := range run.Results {
			run.Results[i].Def = fp.Tests[run.Results[i].ID]
		}
	}
	if c.report != nil {
		c.report.Apply(rep)
	}
	return nil
}

// loadDescribed reads saved results and lays the report file's prose over them.
func loadDescribed(file *config.ReportFile, path string) (*results.Report, error) {
	rep, err := results.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return rep, redescribe(rep, file)
}

// saveDescribed writes results back to the file they were read from, in that file's format, so a
// correction to a report's wording reaches its data as well as its page.
func saveDescribed(rep *results.Report, path string) error {
	if results.IsYAMLPath(path) {
		return rep.WriteYAMLFile(path)
	}
	return rep.WriteFile(path)
}

// redescribe lays a report file's prose over saved results, after checking that its notes still
// name things those results contain.
func redescribe(rep *results.Report, file *config.ReportFile) error {
	if file == nil {
		return nil
	}
	s := config.Scope{}
	for _, run := range rep.Runs {
		s.Targets = append(s.Targets, run.Name)
		for _, r := range run.Results {
			s.Tests, s.Suites = appendNew(s.Tests, r.ID), appendNew(s.Suites, r.Suite)
		}
	}
	if err := file.CheckScope(s); err != nil {
		return err
	}
	file.Apply(rep)
	return nil
}

func appendNew(list []string, v string) []string {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

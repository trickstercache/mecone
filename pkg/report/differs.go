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
	"fmt"
	"slices"
	"strings"

	"github.com/trickstercache/mecone/pkg/results"
)

const (
	listSep       = ", "
	unchangedText = "unchanged"
)

// Differences says, in a line each, what separates a report from its baseline: the tests, the
// client protocols and the product versions. Lines starting "Warning:" flag a comparison that
// no longer isolates the one thing it was meant to.
func Differences(rep, baseline *results.Report) []string {
	lines := []string{testsLine(rep, baseline), protocolsLine(rep, baseline)}
	changed, drifted := versionChanges(rep, baseline)
	lines = append(lines, versionsLine(changed, len(rep.Runs)))
	if len(drifted) > none {
		lines = append(lines, "Warning: the image behind an unchanged version is different for "+strings.Join(drifted, listSep)+".")
	}
	return append(lines, purposeWarnings(rep, baseline, changed+len(drifted))...)
}

// definitions maps each test ID a report ran to the digest of its definition, which is empty in
// results written before digests were recorded.
func definitions(rep *results.Report) map[string]string {
	defs := make(map[string]string)
	for _, run := range rep.Runs {
		for _, r := range run.Results {
			defs[r.ID] = r.Def
		}
	}
	return defs
}

type testChanges struct {
	added, changed, removed int
}

func (c testChanges) any() bool {
	return c.added+c.changed+c.removed > none
}

func compareTests(cur, prev map[string]string) testChanges {
	var c testChanges
	for id, def := range cur {
		was, ok := prev[id]
		switch {
		case !ok:
			c.added++
		case def != unset && was != unset && def != was:
			c.changed++
		default:
			// an unchanged test, or one whose digest is missing on either side, is not counted
		}
	}
	for id := range prev {
		if _, ok := cur[id]; !ok {
			c.removed++
		}
	}
	return c
}

func testsLine(rep, baseline *results.Report) string {
	cur, prev := definitions(rep), definitions(baseline)
	c := compareTests(cur, prev)
	if c.any() {
		return fmt.Sprintf("Tests: %d to %d (%d added, %d changed, %d removed).", len(prev), len(cur), c.added, c.changed, c.removed)
	}
	if fingerprinted(cur) && fingerprinted(prev) {
		return fmt.Sprintf("Tests: %d, %s.", len(cur), unchangedText)
	}
	return fmt.Sprintf("Tests: %d, the same test IDs as the baseline, which predates test fingerprints.", len(cur))
}

func fingerprinted(defs map[string]string) bool {
	for _, def := range defs {
		if def == unset {
			return false
		}
	}
	return len(defs) > none
}

func protocolsOf(rep *results.Report) []string {
	var protos []string
	for _, run := range rep.Runs {
		for _, p := range run.Protocols {
			if !slices.Contains(protos, p) {
				protos = append(protos, p)
			}
		}
	}
	slices.Sort(protos)
	return protos
}

func protocolsLine(rep, baseline *results.Report) string {
	cur, prev := protocolsOf(rep), protocolsOf(baseline)
	if slices.Equal(cur, prev) {
		return fmt.Sprintf("Client protocols: %s, %s.", strings.Join(cur, listSep), unchangedText)
	}
	return fmt.Sprintf("Client protocols: %s to %s.", strings.Join(prev, listSep), strings.Join(cur, listSep))
}

// versionChanges counts the targets whose version differs from the baseline's, and names those
// whose version is the same while the image behind it is not.
func versionChanges(rep, baseline *results.Report) (changed int, drifted []string) {
	base := newBaselines(rep, baseline)
	for _, run := range rep.Runs {
		prev := base.find(run)
		switch {
		case prev == nil:
			continue
		case run.Version != prev.Version || run.Tag != prev.Tag && prev.Tag != unset:
			changed++
		case run.Digest != unset && prev.Digest != unset && run.Digest != prev.Digest:
			drifted = append(drifted, targetName(run))
		default:
			// same version, and nothing to say the image moved
		}
	}
	return changed, drifted
}

func versionsLine(changed, targets int) string {
	if changed == none {
		return "Product versions: " + unchangedText + "."
	}
	return fmt.Sprintf("Product versions: changed for %d of %d targets.", changed, targets)
}

// purposeWarnings flags a comparison that was declared to isolate one kind of change and found
// the other kind as well.
func purposeWarnings(rep, baseline *results.Report, versionDiffs int) []string {
	if rep.Baseline == nil {
		return nil
	}
	testsDiffer := compareTests(definitions(rep), definitions(baseline)).any() ||
		!slices.Equal(protocolsOf(rep), protocolsOf(baseline))
	switch {
	case rep.Baseline.Compares == results.CompareTests && versionDiffs > none:
		return []string{"Warning: this comparison is meant to show test changes only, but product versions or images differ too."}
	case rep.Baseline.Compares == results.CompareVersions && testsDiffer:
		return []string{"Warning: this comparison is meant to show product changes only, but the tests or protocols differ too."}
	default:
		return nil
	}
}

// baselineLabel names the baseline in headings: the label the report gives it, or its date.
func baselineLabel(rep, baseline *results.Report) string {
	if rep.Baseline != nil && rep.Baseline.Label != unset {
		return rep.Baseline.Label
	}
	return "the baseline of " + baseline.Finished.Format("2006-01-02")
}

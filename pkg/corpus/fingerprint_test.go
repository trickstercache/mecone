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

package corpus

import (
	"slices"
	"testing"

	"github.com/trickstercache/mecone/pkg/testdef"
)

const changedTitle = "A different title"

func fingerprintOf(t *testing.T, tests []*testdef.Test) Fingerprint {
	t.Helper()
	f, err := Identify(tests)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestIdentify(t *testing.T) {
	tests := loadDemo(t).Tests()
	f := fingerprintOf(t, tests)
	if len(f.Tests) != len(tests) || len(f.Digest) != digestLength {
		t.Fatalf("fingerprint = %+v", f)
	}
	if f.Tests[testOne] == f.Tests[testTwo] || len(f.Tests[testOne]) != digestLength {
		t.Errorf("per-test digests = %v", f.Tests)
	}
	// the order tests are given in says nothing about what they are
	reversed := slices.Clone(tests)
	slices.Reverse(reversed)
	if got := fingerprintOf(t, reversed); got.Digest != f.Digest {
		t.Errorf("digest depends on order: %q then %q", f.Digest, got.Digest)
	}
}

func TestIdentifyFollowsTheDefinition(t *testing.T) {
	before := fingerprintOf(t, loadDemo(t).Tests())
	changed := loadDemo(t)
	retitled, _ := changed.Test(testOne)
	retitled.Title = changedTitle
	after := fingerprintOf(t, changed.Tests())
	if after.Digest == before.Digest || after.Tests[testOne] == before.Tests[testOne] {
		t.Error("changing a test left its digest alone")
	}
	if after.Tests[testTwo] != before.Tests[testTwo] {
		t.Error("changing one test moved another's digest")
	}
}

func TestIdentifyFollowsTheGroup(t *testing.T) {
	// where a test lives is part of what it is
	before := fingerprintOf(t, loadDemo(t).Tests())
	moved := loadDemo(t).Tests()
	for _, tt := range moved {
		tt.Group = "elsewhere"
	}
	if fingerprintOf(t, moved).Tests[testTwo] == before.Tests[testTwo] {
		t.Error("moving a test to another group left its digest alone")
	}
}

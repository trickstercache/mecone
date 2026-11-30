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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/trickstercache/mecone/pkg/testdef"

	"go.yaml.in/yaml/v3"
)

// digestLength is how many hex characters of a hash a digest keeps: enough to tell tests apart,
// short enough to print.
const (
	digestLength = 12
	noDigest     = ""
)

// Fingerprint identifies a set of tests. Digest covers the whole set and Tests holds one digest
// per test ID; each changes when a definition does, and only then.
type Fingerprint struct {
	Digest string
	Tests  map[string]string
}

// Identify fingerprints tests, whatever order they are given in.
func Identify(tests []*testdef.Test) (Fingerprint, error) {
	f := Fingerprint{Tests: make(map[string]string, len(tests))}
	lines := make([]string, none, len(tests))
	for _, t := range tests {
		d, err := digestOf(t)
		if err != nil {
			return f, fmt.Errorf("test %q: %w", t.ID, err)
		}
		f.Tests[t.ID] = d
		lines = append(lines, t.ID+" "+d)
	}
	slices.Sort(lines)
	f.Digest = shortHash([]byte(strings.Join(lines, "\n")))
	return f, nil
}

// digestOf hashes what a test means rather than how it is written: the definition is reduced to
// plain values with empty fields left out, so neither formatting nor a new optional field moves it.
func digestOf(t *testdef.Test) (string, error) {
	text, err := yaml.Marshal(t)
	if err != nil {
		return noDigest, err
	}
	var plain any
	if err := yaml.Unmarshal(text, &plain); err != nil {
		return "", err
	}
	canonical, err := json.Marshal(plain)
	if err != nil {
		return noDigest, err
	}
	return shortHash(append([]byte(t.Suite+"/"+t.Group+"\n"), canonical...)), nil
}

func shortHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:digestLength]
}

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

package testdef

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Level is the RFC 2119 requirement level a test exercises, which decides how it is scored.
type Level string

const (
	// LevelMust tests an absolute requirement (MUST, MUST NOT, REQUIRED, SHALL).
	LevelMust Level = "must"
	// LevelShould tests a recommendation (SHOULD, SHOULD NOT, RECOMMENDED).
	LevelShould Level = "should"
	// LevelMay tests an optional capability (MAY, OPTIONAL) that an implementation may offer.
	LevelMay Level = "may"
	// LevelInfo observes behavior without judging it; it is reported but never scored.
	LevelInfo Level = "info"
)

const (
	countMin = "min"
	countMax = "max"
)

// Levels lists every level from most to least significant.
var Levels = []Level{LevelMust, LevelShould, LevelMay, LevelInfo}

// Duration is a time.Duration written in Go duration syntax, such as "1500ms" or "3s".
type Duration time.Duration

// UnmarshalYAML decodes a duration string.
func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return fmt.Errorf("line %d: a duration must be a string such as \"3s\"", n.Line)
	}
	v, err := time.ParseDuration(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}
	*d = Duration(v)
	return nil
}

// StatusSet is one or more acceptable status codes, written as a number or a list of numbers.
type StatusSet []int

// UnmarshalYAML decodes a status code or a list of them.
func (s *StatusSet) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var code int
		if err := n.Decode(&code); err != nil {
			return err
		}
		*s = StatusSet{code}
		return nil
	}
	var codes []int
	if err := n.Decode(&codes); err != nil {
		return err
	}
	*s = codes
	return nil
}

// Contains reports whether code is in the set.
func (s StatusSet) Contains(code int) bool {
	return slices.Contains(s, code)
}

// Methods is one or more acceptable request methods, written as a name or a list of names.
type Methods []string

// UnmarshalYAML decodes a method name or a list of them.
func (m *Methods) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*m = Methods{n.Value}
		return nil
	}
	var names []string
	if err := n.Decode(&names); err != nil {
		return err
	}
	*m = names
	return nil
}

// RawRequests is one or more requests written to the proxy byte for byte, as a string or a list
// of strings. Several are written one after another without waiting for replies.
type RawRequests []string

// UnmarshalYAML decodes one raw request or a list of them.
func (r *RawRequests) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*r = RawRequests{n.Value}
		return nil
	}
	var requests []string
	if err := n.Decode(&requests); err != nil {
		return err
	}
	*r = requests
	return nil
}

// Count bounds how many times something may happen. It is written as one number, for exactly
// that many, or as {min: 1, max: 2} with either bound left out.
type Count struct {
	Min *int `yaml:"min,omitempty"`
	Max *int `yaml:"max,omitempty"`
}

// UnmarshalYAML decodes a number or a {min, max} mapping.
func (c *Count) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var exact int
		if err := n.Decode(&exact); err != nil {
			return err
		}
		c.Min, c.Max = &exact, &exact
		return nil
	}
	// decoding a node skips the strict field check a whole document gets, so it is repeated here
	var bounds map[string]int
	if err := n.Decode(&bounds); err != nil {
		return err
	}
	for key, v := range bounds {
		switch key {
		case countMin:
			c.Min = &v
		case countMax:
			c.Max = &v
		default:
			return fmt.Errorf("line %d: a count has min and max, not %q", n.Line, key)
		}
	}
	return nil
}

// Allows reports whether n is within the bounds.
func (c Count) Allows(n int) bool {
	return (c.Min == nil || n >= *c.Min) && (c.Max == nil || n <= *c.Max)
}

// String describes the bounds for a failure message.
func (c Count) String() string {
	switch {
	case c.Min != nil && c.Max != nil && *c.Min == *c.Max:
		return fmt.Sprintf("exactly %d", *c.Min)
	case c.Min != nil && c.Max != nil:
		return fmt.Sprintf("%d to %d", *c.Min, *c.Max)
	case c.Min != nil:
		return fmt.Sprintf("at least %d", *c.Min)
	case c.Max != nil:
		return fmt.Sprintf("at most %d", *c.Max)
	default:
		return "any number"
	}
}

// SameAs compares response fields with an earlier step's, for values a test cannot know in
// advance, such as the Date an origin stamped on a response that is later served from storage.
type SameAs struct {
	// Step is the 1-based number of the earlier request step.
	Step    int      `yaml:"step"`
	Headers []string `yaml:"headers"`
}

// AnyStep is an expectation that at least one of several request steps must meet in full, for
// what only some of a set of concurrent requests can show.
type AnyStep struct {
	// Steps are the 1-based numbers of the request steps.
	Steps  []int   `yaml:"steps"`
	Expect *Expect `yaml:"expect"`
}

// Elapsed bounds how long a request may take, from sending it to reading the last of its body.
type Elapsed struct {
	Min Duration `yaml:"min,omitempty"`
	Max Duration `yaml:"max,omitempty"`
}

// Ref cites a specification section as RFC<number>#<section>, such as RFC9111#5.2.2.5. Work that
// is not yet an RFC is cited as an Internet-Draft with its revision: draft-ietf-example-name-07#3.
type Ref string

const (
	sectionPattern = `(#[0-9A-Za-z]([0-9A-Za-z.-]*[0-9A-Za-z])?)?$`
	rfcPrefix      = "RFC"
	draftPrefix    = "draft-"
	sectionMark    = "#"
)

var (
	refPattern   = regexp.MustCompile(`^RFC[1-9][0-9]*` + sectionPattern)
	draftPattern = regexp.MustCompile(`^draft(-[a-z0-9]+)+-[0-9]{2}` + sectionPattern)
)

// Valid reports whether the reference is well formed.
func (r Ref) Valid() bool {
	return refPattern.MatchString(string(r)) || draftPattern.MatchString(string(r))
}

// IsDraft reports whether the reference cites an Internet-Draft, which is not yet a standard.
func (r Ref) IsDraft() bool {
	return strings.HasPrefix(string(r), draftPrefix)
}

// URL returns where the cited document and section can be read: the RFC Editor for an RFC, the
// IETF datatracker for an Internet-Draft.
func (r Ref) URL() string {
	doc, section, _ := strings.Cut(string(r), sectionMark)
	u := "https://www.rfc-editor.org/rfc/rfc" + strings.TrimPrefix(doc, rfcPrefix)
	if strings.HasPrefix(doc, draftPrefix) {
		u = "https://datatracker.ietf.org/doc/html/" + doc
	}
	if section != "" {
		u += "#section-" + section
	}
	return u
}

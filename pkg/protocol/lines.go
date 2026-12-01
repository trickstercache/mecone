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

package protocol

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	templateOpen     = "${"
	templateClose    = "}"
	templateNow      = "now"
	templateTestPath = "test_path"
	templateHost     = "host"
	templateScheme   = "scheme"
	templateStep     = "step"
	// templateContentLength stands for the length of a raw request's content, which is filled
	// in once the rest of the request has been rendered
	templateContentLength = "content_length"
	// ContentLengthMark is what ${content_length} is left as until the content can be counted.
	ContentLengthMark = templateOpen + templateContentLength + templateClose
	templateRepeat    = "repeat:"
	templateSep       = ":"
	formatSep         = "|"

	minRepeat      = 1
	maxRepeatBytes = 1 << 20

	pauseOpen = templateOpen + "pause:"
	noPause   = 0
	// maxPause bounds one stall in a raw response, so a mistyped duration cannot hang a run
	maxPause = 10 * time.Second
)

// RawPart is a stretch of a raw response and how long the origin stalls after sending it.
type RawPart struct {
	Text  string
	Pause time.Duration
}

// SplitRaw cuts a raw response at each ${pause:DURATION} mark, where the origin is to send what
// it has so far and stall before going on. The parts still hold every other template.
func SplitRaw(raw string) ([]RawPart, error) {
	var parts []RawPart
	for {
		before, rest, found := strings.Cut(raw, pauseOpen)
		if !found {
			return append(parts, RawPart{Text: raw}), nil
		}
		length, after, closed := strings.Cut(rest, templateClose)
		pause, err := time.ParseDuration(length)
		if !closed || err != nil || pause <= noPause || pause > maxPause {
			return nil, fmt.Errorf("template ${pause:%s}: want a duration up to %s", length, maxPause)
		}
		parts = append(parts, RawPart{Text: before, Pause: pause})
		raw = after
	}
}

// dateLayouts are the three formats a recipient of an HTTP-date must accept. The default is the
// one senders must generate; the other two are obsolete and exist to test that acceptance.
var dateLayouts = map[string]string{
	"":        http.TimeFormat,
	"rfc850":  "Monday, 02-Jan-06 15:04:05 GMT",
	"asctime": time.ANSIC,
}

// SplitLine splits a "Name: value" header line; hasValue is false when the line has no colon.
func SplitLine(line string) (name, value string, hasValue bool) {
	name, value, hasValue = strings.Cut(line, ":")
	return strings.TrimSpace(name), strings.Trim(value, " \t"), hasValue
}

// Scope is what a template can refer to: the clock, and the test whose message is being built.
type Scope struct {
	Now time.Time
	// TestPath is the path every request of the test starts with, such as /t/0123...; it lets a
	// field value name another URL of the same test.
	TestPath string
	// Host is the authority of the proxy a raw request is written to, and Step the number of the
	// step sending it; a raw request has to write its own Host and Mecone-Step fields.
	Host string
	Step int
	// Scheme is the scheme of the URL a frames step is for: http or https.
	Scheme string
}

// Expand replaces the date templates in v, relative to now. See ExpandIn for every template.
func Expand(v string, now time.Time) string {
	return ExpandIn(v, Scope{Now: now})
}

// ExpandIn replaces each template in v:
//
//	${now}, ${now+1h}, ${now-90s}   an HTTP-date that far from now
//	${now+1h|rfc850}                the same in the obsolete RFC 850 format
//	${now+1h|asctime}               the same in the obsolete asctime format
//	${repeat:N:text}                text, N times over
//	${test_path}                    the path the test's requests start with
//	${host}                         the proxy's host and port, for a raw request's Host field
//	${step}                         the number of the step, for a raw request's Mecone-Step field
//	${scheme}                       http or https, for an HTTP/2 request's :scheme
//	${content_length}               left as written, for a raw request's sender to fill in
//
// Malformed templates are left untouched; CheckTemplates reports them.
func ExpandIn(v string, s Scope) string {
	out, err := expandTemplates(v, s)
	if err != nil {
		return v
	}
	return out
}

// CheckTemplates returns an error when v contains a malformed template.
func CheckTemplates(v string) error {
	_, err := expandTemplates(v, Scope{})
	return err
}

func expandTemplates(v string, s Scope) (string, error) {
	before, rest, found := strings.Cut(v, templateOpen)
	if !found {
		return v, nil
	}
	out := []byte(before)
	for found {
		name, after, closed := strings.Cut(rest, templateClose)
		if !closed {
			return "", fmt.Errorf("unterminated template in %q", v)
		}
		text, err := render(name, s)
		if err != nil {
			return "", err
		}
		out = append(out, text...)
		before, rest, found = strings.Cut(after, templateOpen)
		out = append(out, before...)
	}
	return string(out), nil
}

func render(name string, s Scope) (string, error) {
	switch {
	case name == templateTestPath:
		return s.TestPath, nil
	case name == templateHost:
		return s.Host, nil
	case name == templateScheme:
		return s.Scheme, nil
	case name == templateStep:
		return strconv.Itoa(s.Step), nil
	case name == templateContentLength:
		// only whoever has the whole message can count its content, so this one is left for them
		return ContentLengthMark, nil
	case strings.HasPrefix(name, templateRepeat):
		return renderRepeat(name)
	default:
		return renderDate(name, s.Now)
	}
}

// renderRepeat expands repeat:N:text, which is how a test writes a field value or a path far
// longer than anyone would type.
func renderRepeat(name string) (string, error) {
	count, text, ok := strings.Cut(strings.TrimPrefix(name, templateRepeat), templateSep)
	n, err := strconv.Atoi(count)
	switch {
	case !ok || err != nil || text == "":
		return "", fmt.Errorf("template ${%s}: want repeat:COUNT:TEXT", name)
	case n < minRepeat || n*len(text) > maxRepeatBytes:
		return "", fmt.Errorf("template ${%s}: must produce 1 to %d bytes", name, maxRepeatBytes)
	}
	return strings.Repeat(text, n), nil
}

func renderDate(name string, now time.Time) (string, error) {
	when, format, _ := strings.Cut(name, formatSep)
	layout, ok := dateLayouts[format]
	if !ok {
		return "", fmt.Errorf("template ${%s}: unknown date format %q (want rfc850 or asctime)", name, format)
	}
	d, err := parseTemplate(when)
	if err != nil {
		return "", err
	}
	return now.Add(d).UTC().Format(layout), nil
}

func parseTemplate(t string) (offset time.Duration, err error) {
	if t == templateNow {
		return offset, nil
	}
	rest, ok := strings.CutPrefix(t, templateNow)
	switch {
	case !ok:
		return offset, fmt.Errorf("unknown template ${%s}", t)
	case !strings.HasPrefix(rest, "+") && !strings.HasPrefix(rest, "-"):
		return offset, fmt.Errorf("template ${%s}: offset must start with + or -", t)
	}
	offset, err = time.ParseDuration(rest)
	if err != nil {
		return offset, fmt.Errorf("template ${%s}: %w", t, err)
	}
	return offset, nil
}

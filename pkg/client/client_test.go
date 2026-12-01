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

package client

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trickstercache/mecone/pkg/corpus"
	"github.com/trickstercache/mecone/pkg/origin"
	"github.com/trickstercache/mecone/pkg/proto"
	"github.com/trickstercache/mecone/pkg/protocol"
	"github.com/trickstercache/mecone/pkg/rawh3"
	"github.com/trickstercache/mecone/pkg/rawhttp"
	"github.com/trickstercache/mecone/pkg/results"
	"github.com/trickstercache/mecone/pkg/testdef"

	"golang.org/x/net/http2"
)

const (
	proxyURL          = "http://proxy"
	wrongVersion      = protocol.Version + 1
	parallelStepCount = 2
	e2eGroup          = `group: basics
title: Basics
refs: [RFC9110#9.3.1]
tests:
  - id: basics-forwarded
    title: A no-store response is fetched every time
    level: must
    responses:
      nostore:
        headers: ["Cache-Control: no-store"]
        body: fresh every time
    steps:
      - arrange: true
        expect: {forwarded: true}
      - path: /file.txt
        query: q=1
        headers: ["X-Mecone-Probe: ${now}"]
        expect:
          status: 200
          body: fresh every time
          forwarded: true
          forwarded_headers: [X-Mecone-Probe]
  - id: basics-reuse
    title: A fresh response is reused
    level: may
    responses:
      fresh:
        headers: ["Cache-Control: max-age=60"]
    steps:
      - arrange: true
      - wait: 10ms
      - expect: {forwarded: false}
  - id: basics-needs-reuse
    title: Runs only when reuse works
    level: must
    requires: [basics-reuse]
    steps: [{}]
  - id: basics-h1-only
    title: Only over HTTP/1.1
    level: must
    protocols: [h1]
    steps: [{expect: {forwarded: true}}]
  - id: basics-broken-arrange
    title: The arrange step cannot succeed
    level: must
    steps:
      - arrange: true
        expect: {status: 418}
      - {}
  - id: basics-hints-and-trailers
    title: Early hints and trailers pass through
    level: must
    responses:
      extras:
        interim: [{status: 103, headers: ["Link: </a.css>; rel=preload"]}]
        trailers: ["Mecone-Sum: 42"]
        body: extras
    steps:
      - headers: ["TE: trailers"]
        expect:
          interim: [103]
          trailers: ["Mecone-Sum: 42"]
  - id: basics-disconnect
    title: The origin hangs up
    level: must
    responses:
      gone: {disconnect: true}
    steps: [{expect: {status: 200}}]
  - id: basics-host-override
    title: A Host header line sets the request host
    level: info
    steps:
      - headers: ["Host: example.test"]
        expect:
          forwarded: true
          forwarded_headers: ["Host: example.test"]
`
	cachePath       = "/a.txt"
	cacheBody       = "cached payload"
	cacheSteps      = 2
	firstStepNumber = 1
	noError         = ""
	noMS            = 0
	cacheGroup      = `group: hit
title: Cache hits
refs: [RFC9111#4]
tests:
  - id: cache-hit
    title: A stored response is served without contacting the origin
    level: must
    responses:
      cacheable:
        headers: ["Cache-Control: max-age=60"]
        body: cached payload
    steps:
      - path: /a.txt
        expect: {status: 200, body: cached payload, forwarded: true}
      - path: /a.txt
        expect: {status: 200, body: cached payload, forwarded: false}
`
)

const (
	testTimeout  = 5 * time.Second
	cancelAfter  = 200 * time.Millisecond
	single       = 1
	minIsolated  = 2
	mismatches   = 3
	stepTestID   = "abc"
	nowhereURL   = "http://127.0.0.1:1"
	loopbackIP   = "127.0.0.1"
	ownerOnly    = 0o600
	messageError = 0x10e
	scopedPath   = "/t/x"
	opaque       = "opaque"
	framesUnmet  = 4
	endBoth      = 5
	rawFrame     = 4
	unknownType  = 16
	goAwayLen    = 8
	suiteName    = "e2e"

	refusedProbes = 3
	neverForwards = 1 << 30
	idWildcard    = "{id}"
)

func loadGroup(t *testing.T, suite, group, src string) []*testdef.Test {
	t.Helper()
	c, err := corpus.Load(fstest.MapFS{
		suite + "/suite.yaml":         {Data: []byte("id: " + suite + "\ntitle: " + suite + "\n")},
		suite + "/" + group + ".yaml": {Data: []byte(src)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c.Tests()
}

func loadTests(t *testing.T) []*testdef.Test {
	t.Helper()
	return loadGroup(t, suiteName, "basics", e2eGroup)
}

func oneTest() []*testdef.Test {
	return []*testdef.Test{{ID: "x", Level: testdef.LevelMust, Steps: []*testdef.Step{{}}}}
}

func startOrigin(t *testing.T) *url.URL {
	t.Helper()
	ts := httptest.NewServer(origin.New(origin.Options{}).Handler())
	t.Cleanup(ts.Close)
	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func startProxy(t *testing.T, originURL *url.URL, p proto.Proto) string {
	t.Helper()
	ts := httptest.NewUnstartedServer(httputil.NewSingleHostReverseProxy(originURL))
	switch p {
	case proto.H2:
		ts.EnableHTTP2 = true
		ts.StartTLS()
	case proto.H2C:
		ps := new(http.Protocols)
		ps.SetHTTP1(true)
		ps.SetUnencryptedHTTP2(true)
		ts.Config.Protocols = ps
		ts.Start()
	default:
		ts.Start()
	}
	t.Cleanup(ts.Close)
	return ts.URL
}

// startCachingProxy fronts the origin with a proxy that stores the first response for a path and
// answers every later request for it without contacting the origin.
func startCachingProxy(t *testing.T, originURL *url.URL) string {
	t.Helper()
	rp := httputil.NewSingleHostReverseProxy(originURL)
	var mu sync.Mutex
	cache := make(map[string][]byte)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if body, stored := cache[r.URL.Path]; stored {
			_, _ = w.Write(body)
			return
		}
		rec := httptest.NewRecorder()
		rp.ServeHTTP(rec, r)
		resp := rec.Result()
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		cache[r.URL.Path] = body
		maps.Copy(w.Header(), resp.Header)
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
	}))
	t.Cleanup(ts.Close)
	return ts.URL
}

func mustNew(t *testing.T, o Options) *Runner {
	t.Helper()
	r, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func mustRun(t *testing.T, o Options, tests []*testdef.Test) *results.Run {
	t.Helper()
	run, err := mustNew(t, o).Run(t.Context(), tests)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func proxyOutcomes(p proto.Proto) map[string]results.Outcome {
	want := map[string]results.Outcome{
		"basics-forwarded":          results.Pass,
		"basics-reuse":              results.Fail,
		"basics-needs-reuse":        results.Skipped,
		"basics-h1-only":            results.Pass,
		"basics-broken-arrange":     results.Inconclusive,
		"basics-hints-and-trailers": results.Pass,
		"basics-disconnect":         results.Fail,
		"basics-host-override":      results.Pass,
	}
	if p != proto.H1 {
		want["basics-h1-only"] = results.Skipped
	}
	return want
}

func checkOutcomes(t *testing.T, run *results.Run, want map[string]results.Outcome) {
	t.Helper()
	if len(run.Results) != len(want) {
		t.Fatalf("got %d results, want %d", len(run.Results), len(want))
	}
	for _, res := range run.Results {
		checkOutcome(t, res, want[res.ID])
	}
}

func checkOutcome(t *testing.T, res results.Result, want results.Outcome) {
	t.Helper()
	if res.Outcome != want {
		t.Errorf("%s: %s, want %s: %v", res.ID, res.Outcome, want, res.Messages)
	}
	if !slices.Equal(res.Refs, []testdef.Ref{"RFC9110#9.3.1"}) {
		t.Errorf("%s: refs = %v", res.ID, res.Refs)
	}
	if res.ID == "basics-forwarded" && res.OriginProto != string(proto.H1) {
		t.Errorf("origin protocol = %q", res.OriginProto)
	}
}

func TestRunThroughProxy(t *testing.T) {
	tests := loadTests(t)
	originURL := startOrigin(t)
	for _, p := range []proto.Proto{proto.H1, proto.H2, proto.H2C} {
		t.Run(string(p), func(t *testing.T) {
			run := mustRun(t, Options{
				Target:        startProxy(t, originURL, p),
				OriginControl: originURL.String(),
				Protocols:     []proto.Proto{p},
				Insecure:      true,
				Timeout:       testTimeout,
			}, tests)
			checkOutcomes(t, run, proxyOutcomes(p))
		})
	}
}

func TestRunInBandControl(t *testing.T) {
	target := startProxy(t, startOrigin(t), proto.H1)
	run := mustRun(t, Options{Target: target + "/"}, loadTests(t)[:single])
	if res := run.Results[first]; res.Outcome != results.Pass || run.Protocols[first] != string(proto.H1) {
		t.Errorf("in-band run: %+v", res)
	}
}

func TestRunBadRequest(t *testing.T) {
	bad := &testdef.Test{ID: "bad", Level: testdef.LevelMust, Steps: []*testdef.Step{{Method: "BAD METHOD"}}}
	run := mustRun(t, Options{Target: startOrigin(t).String()}, []*testdef.Test{bad})
	res := run.Results[first]
	if res.Outcome != results.Fail || !strings.Contains(res.Messages[first], "request failed") {
		t.Fatalf("result = %+v", res)
	}
	if step := res.Steps[first]; step.Error == noError || step.Forwarded {
		t.Errorf("step record = %+v", step)
	}
}

func checkStepRecord(t *testing.T, i int, s results.Step) {
	t.Helper()
	if s.Step != i+firstStepNumber || s.Method != http.MethodGet || s.Path != cachePath {
		t.Errorf("step record %d = %+v", i, s)
	}
	if s.Status != http.StatusOK || s.Bytes != len(cacheBody) || s.Error != noError {
		t.Errorf("step %d: status %d, %d bytes, error %q", s.Step, s.Status, s.Bytes, s.Error)
	}
	if s.TTFBMS <= noMS || s.TotalMS < s.TTFBMS {
		t.Errorf("step %d: ttfb %v ms, total %v ms", s.Step, s.TTFBMS, s.TotalMS)
	}
}

func TestStepRecords(t *testing.T) {
	originURL := startOrigin(t)
	run := mustRun(t, Options{
		Target:        startCachingProxy(t, originURL),
		OriginControl: originURL.String(),
		Timeout:       testTimeout,
	}, loadGroup(t, "cache", "hit", cacheGroup))
	res := run.Results[first]
	if res.Outcome != results.Pass {
		t.Fatalf("outcome = %s: %v", res.Outcome, res.Messages)
	}
	if len(res.Steps) != cacheSteps {
		t.Fatalf("got %d step records, want %d", len(res.Steps), cacheSteps)
	}
	for i, s := range res.Steps {
		checkStepRecord(t, i, s)
	}
	miss, hit := res.Steps[first], res.Steps[cacheSteps-firstStepNumber]
	if !miss.Forwarded || hit.Forwarded {
		t.Errorf("forwarded: miss %v, hit %v", miss.Forwarded, hit.Forwarded)
	}
	if miss.Reused || !hit.Reused {
		t.Errorf("connection reused: miss %v, hit %v", miss.Reused, hit.Reused)
	}
}

func TestParallelStepsStartTogether(t *testing.T) {
	var mu sync.Mutex
	arrived := none
	ready := make(chan struct{})
	ts := httptest.NewServer(overlapHandler(&mu, &arrived, ready))
	defer ts.Close()
	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	steps := []*testdef.Step{{Parallel: true}, {Parallel: true}}
	obs := link{hc: ts.Client(), base: u}.sendSteps(t.Context(), "parallel", steps)
	for i, o := range obs {
		if o.Err != nil || o.Status != http.StatusOK {
			t.Errorf("step %d: status %d, error %v", i+stepIncrement, o.Status, o.Err)
		}
	}
}

func overlapHandler(mu *sync.Mutex, arrived *int, ready chan struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		*arrived++
		if *arrived == parallelStepCount {
			close(ready)
		}
		mu.Unlock()
		select {
		case <-ready:
		case <-time.After(time.Second):
			http.Error(w, "requests did not overlap", http.StatusGatewayTimeout)
		}
	})
}

func TestRunCanceled(t *testing.T) {
	r := mustNew(t, Options{Target: startOrigin(t).String(), Concurrency: single})
	long := testdef.Duration(testTimeout)
	slow := &testdef.Test{ID: "slow", Level: testdef.LevelMust, Steps: []*testdef.Step{{}, {Wait: &long}, {}}}
	ctx, cancel := context.WithTimeout(t.Context(), cancelAfter)
	defer cancel()
	run, err := r.Run(ctx, []*testdef.Test{slow, {ID: "quick", Level: testdef.LevelMust, Steps: []*testdef.Step{{}}}})
	if err != nil {
		t.Fatal(err)
	}
	if run.Results[first].Outcome != results.Error {
		t.Errorf("slow test: %+v", run.Results[first])
	}
}

func fakeOrigin(t *testing.T, protocolVersion, putStatus, logStatus int) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+protocol.InfoPath, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(protocol.Info{Protocol: protocolVersion})
	})
	mux.HandleFunc("PUT "+protocol.ScriptsPath+idWildcard, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(putStatus)
	})
	mux.HandleFunc("DELETE "+protocol.ScriptsPath+idWildcard, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET "+protocol.LogsPath+idWildcard, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", logStatus)
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestRunControlFailures(t *testing.T) {
	cases := map[string]struct {
		target    string
		wantInMsg string
	}{
		"upload fails": {fakeOrigin(t, protocol.Version, http.StatusInternalServerError, http.StatusOK), "uploading script"},
		"log fails":    {fakeOrigin(t, protocol.Version, http.StatusNoContent, http.StatusInternalServerError), "fetching origin log"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			run := mustRun(t, Options{Target: tc.target}, oneTest())
			if res := run.Results[first]; res.Outcome != results.Error || !strings.Contains(res.Messages[first], tc.wantInMsg) {
				t.Errorf("result = %+v", res)
			}
		})
	}
}

func TestRunHandshakeFailures(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	cases := map[string]string{
		"version mismatch": fakeOrigin(t, wrongVersion, http.StatusNoContent, http.StatusOK),
		"closed origin":    closed.URL,
	}
	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			r := mustNew(t, Options{Target: target, Timeout: time.Second})
			if _, err := r.Run(t.Context(), oneTest()); err == nil {
				t.Error("Run succeeded")
			}
		})
	}
}

func TestNewErrors(t *testing.T) {
	cases := map[string]Options{
		"empty target":  {},
		"ftp target":    {Target: "ftp://proxy"},
		"no host":       {Target: "http://"},
		"bad url":       {Target: "http://[::1"},
		"h2 over http":  {Target: proxyURL, Protocols: []proto.Proto{proto.H2}},
		"h3 over http":  {Target: proxyURL, Protocols: []proto.Proto{proto.H3}},
		"bad control":   {Target: proxyURL, OriginControl: "origin:8000"},
		"unknown proto": {Target: proxyURL, Protocols: []proto.Proto{"h9"}},
	}
	for name, o := range cases {
		if _, err := New(o); err == nil {
			t.Errorf("%s: New succeeded", name)
		}
	}
	if _, err := New(Options{Target: "https://proxy", Protocols: []proto.Proto{proto.H3}}); err != nil {
		t.Errorf("h3 over https: %v", err)
	}
}

func TestEachTestHasItsOwnConnections(t *testing.T) {
	// one test at a time, so a shared pool would hand each test the connection the last one left
	run := mustRun(t, Options{Target: startOrigin(t).String(), Concurrency: single}, loadTests(t))
	var began int
	for _, r := range run.Results {
		if len(r.Steps) == none {
			continue
		}
		began++
		if r.Steps[first].Reused {
			t.Errorf("%s began on a connection another test had used", r.ID)
		}
	}
	if began < minIsolated {
		t.Fatalf("only %d tests made a request; nothing was compared", began)
	}
}

const forwardedGroup = `group: forwarded
title: What reaches the origin
refs: [RFC9110#9.3.1]
tests:
  - id: forwarded-as-sent
    title: The origin receives the method, path and query exactly as sent
    level: must
    steps:
      - method: POST
        path: /a%2Fb//c/./d/../e
        query: b=2&a=1
        body: payload
        expect:
          forwarded_method: POST
          forwarded_target: "/a%2Fb//c/./d/../e?b=2&a=1"
          forwarded_count: 1
          unsolicited_count: 0
  - id: forwarded-alternatives
    title: Either of two acceptable answers passes
    level: must
    steps:
      - expect:
          any_of:
            - {status: 404}
            - {status: 200, headers: ["Content-Type: !text/html"]}
  - id: forwarded-mismatch
    title: Every forwarded expectation that is not met is reported
    level: must
    steps:
      - path: /sent
        expect:
          forwarded_method: [HEAD, PUT]
          forwarded_target: /other
          forwarded_count: {min: 2}
`

func TestForwardedExpectations(t *testing.T) {
	run := mustRun(t, Options{Target: startOrigin(t).String()}, loadGroup(t, suiteName, "forwarded", forwardedGroup))
	checkOutcomes(t, run, map[string]results.Outcome{
		"forwarded-as-sent":      results.Pass,
		"forwarded-alternatives": results.Pass,
		"forwarded-mismatch":     results.Fail,
	})
	for _, r := range run.Results {
		if r.ID == "forwarded-mismatch" && len(r.Messages) != mismatches {
			t.Errorf("%d expectations reported, want %d: %v", len(r.Messages), mismatches, r.Messages)
		}
	}
}

func TestStepURL(t *testing.T) {
	base, err := url.Parse("http://proxy.test:8080/base%20path/?ignored=1#fragment")
	if err != nil {
		t.Fatal(err)
	}
	u, err := stepURL(base, stepTestID, &testdef.Step{Path: "/a%2Fb//c/../d", Query: "x=%20"})
	if err != nil {
		t.Fatal(err)
	}
	// the base's own path is kept as it was written, and its query and fragment are left behind
	if got, want := u.String(), "http://proxy.test:8080/base%20path/t/"+stepTestID+"/a%2Fb//c/../d?x=%20"; got != want {
		t.Errorf("step URL = %q, want %q", got, want)
	}
	long, err := stepURL(base, stepTestID, &testdef.Step{Path: "/${repeat:3:ab}", Query: "q=${repeat:2:x}&at=${test_path}"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := long.String(), "http://proxy.test:8080/base%20path/t/"+stepTestID+"/ababab?q=xx&at=/t/"+stepTestID; got != want {
		t.Errorf("templated step URL = %q, want %q", got, want)
	}
	if _, err := stepURL(base, stepTestID, &testdef.Step{Path: "/a%zz"}); err == nil {
		t.Error("a path whose encoding does not parse was given a URL")
	}
	r := mustNew(t, Options{Target: startOrigin(t).String()})
	direct := link{hc: http.DefaultClient, base: r.target}
	if obs := direct.send(t.Context(), stepTestID, single, &testdef.Step{Path: "/a%zz"}); obs.Err == nil {
		t.Error("a step whose path cannot be sent reported no error")
	}
}

const isolationGroup = `group: isolation
title: Tests that run alone
refs: [RFC9110#9.3.1]
tests:
  - id: isolation-ordinary-one
    title: An ordinary test
    level: must
    responses:
      slow: {delay: 150ms}
    steps:
      - path: /ordinary
  - id: isolation-ordinary-two
    title: Another ordinary test
    level: must
    responses:
      slow: {delay: 150ms}
    steps:
      - path: /ordinary
  - id: isolation-alone
    title: A test that says it must run alone
    level: must
    isolated: true
    responses:
      slow: {delay: 50ms}
    steps:
      - path: /isolated
  - id: isolation-dropped
    title: A test whose origin drops the connection
    level: must
    responses:
      dropped: {disconnect: true}
    steps:
      - path: /isolated
        expect: {may_fail: true}
  - id: isolation-dependent
    title: A test that requires one that runs alone
    level: must
    requires: [isolation-alone]
    responses:
      slow: {delay: 50ms}
    steps:
      - path: /isolated
`

// overlapProxy forwards to the origin and counts every time an isolated test's request was in
// flight alongside any other test's.
func overlapProxy(t *testing.T, originURL *url.URL) (target string, overlaps *atomic.Int32) {
	t.Helper()
	overlaps = new(atomic.Int32)
	var inFlight, isolatedInFlight atomic.Int32
	proxy := httputil.NewSingleHostReverseProxy(originURL)
	proxy.ErrorLog = log.New(io.Discard, "", none)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		alone := strings.HasSuffix(r.URL.Path, "/isolated")
		others := inFlight.Add(single) - single
		defer inFlight.Add(-single)
		if alone {
			isolatedInFlight.Add(single)
			defer isolatedInFlight.Add(-single)
		}
		if (alone && others > none) || (!alone && isolatedInFlight.Load() > none) {
			overlaps.Add(single)
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	return ts.URL, overlaps
}

func TestIsolatedTestsRunAlone(t *testing.T) {
	originURL := startOrigin(t)
	target, overlaps := overlapProxy(t, originURL)
	tests := loadGroup(t, suiteName, "isolation", isolationGroup)
	run := mustRun(t, Options{Target: target, OriginControl: originURL.String(), Timeout: testTimeout}, tests)
	for _, r := range run.Results {
		if r.Outcome != results.Pass {
			t.Errorf("%s: %s: %v", r.ID, r.Outcome, r.Messages)
		}
	}
	if n := overlaps.Load(); n != none {
		t.Errorf("an isolated test's request overlapped another test's %d time(s)", n)
	}
}

func TestIsolatedTests(t *testing.T) {
	got := isolatedTests(loadGroup(t, suiteName, "isolation", isolationGroup))
	want := map[string]bool{
		"isolation-ordinary-one": false, "isolation-ordinary-two": false,
		"isolation-alone": true, "isolation-dropped": true, "isolation-dependent": true,
	}
	if !maps.Equal(got, want) {
		t.Errorf("isolated = %v, want %v", got, want)
	}
}

func TestGateCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	g := newGate(single)
	// an isolated job that is canceled while ordinary jobs are still running never starts
	if _, ok := g.alone(ctx); ok {
		t.Error("an isolated job entered after the run was canceled")
	}
	close(g.quiet)
	g.solo <- struct{}{}
	if _, ok := g.alone(ctx); ok {
		t.Error("an isolated job entered a taken slot after the run was canceled")
	}
}

// refusing answers 502 to its first few requests and forwards after that, as a proxy does while
// it still remembers the origin failing.
func refusing(t *testing.T, originURL *url.URL, refusals int32) (target string, asked *atomic.Int32) {
	t.Helper()
	asked = new(atomic.Int32)
	proxy := httputil.NewSingleHostReverseProxy(originURL)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked.Add(single) <= refusals {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	return ts.URL, asked
}

func quickRecovery(t *testing.T, limit time.Duration) {
	t.Helper()
	l, i := recoveryLimit, recoveryInterval
	t.Cleanup(func() { recoveryLimit, recoveryInterval = l, i })
	recoveryLimit, recoveryInterval = limit, time.Millisecond
}

func TestAwaitForwarding(t *testing.T) {
	quickRecovery(t, testTimeout)
	originURL := startOrigin(t)
	target, asked := refusing(t, originURL, refusedProbes)
	r := mustNew(t, Options{Target: target, OriginControl: originURL.String()})
	r.awaitForwarding(t.Context(), proto.H1)
	if got := asked.Load(); got != refusedProbes+single {
		t.Errorf("the proxy was asked %d times, want %d refusals and one answer", got, refusedProbes)
	}
}

func TestAwaitForwardingGivesUp(t *testing.T) {
	quickRecovery(t, time.Millisecond)
	originURL := startOrigin(t)
	target, asked := refusing(t, originURL, neverForwards)
	r := mustNew(t, Options{Target: target, OriginControl: originURL.String()})
	// a proxy that never recovers delays the test by the limit and no more
	r.awaitForwarding(t.Context(), proto.H1)
	if asked.Load() == none {
		t.Error("the proxy was never asked")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	quickRecovery(t, testTimeout)
	before := asked.Load()
	r.awaitForwarding(ctx, proto.H1)
	if got := asked.Load() - before; got > single {
		t.Errorf("a canceled run kept asking: %d more requests", got)
	}
	// a target nothing listens on cannot be asked at all, which is not forwarding either
	dead := mustNew(t, Options{Target: nowhereURL, OriginControl: originURL.String()})
	if forwards(t.Context(), link{hc: http.DefaultClient, base: dead.target}) {
		t.Error("an unreachable proxy was taken to be forwarding")
	}
}

const behaviorsGroup = `group: behaviors
title: How content travels in both directions
refs: [RFC9110#9.3.1]
tests:
  - id: behaviors-request-content
    title: Sized and chunked request content, and its trailers, reach the origin whole
    level: must
    steps:
      - method: POST
        body_size: 9000
        chunked: true
        headers: ["X-Where: ${test_path}"]
        trailers: ["X-Sum: abc"]
        expect:
          status: 200
          forwarded_body_size: 9000
          forwarded_trailers: ["X-Sum: abc"]
          forwarded_headers: ["Transfer-Encoding: chunked", "X-Where: ~^/t/[0-9a-f]+$"]
          forwarded_headers_absent: [Content-Length]
          forwarded_version: HTTP/1.1
      - method: PUT
        body: payload
        expect:
          forwarded_body: payload
          forwarded_body_size: 7
          forwarded_headers: ["Content-Length: 7"]
          forwarded_header_lines: {Content-Length: 1}
  - id: behaviors-response-shape
    title: A response's framing, length and connection handling are observed
    level: must
    responses:
      pieces:
        headers: ["Set-Cookie: a=1", "Set-Cookie: b=2"]
        body_size: 5000
        chunk_size: 1024
      plain:
        headers: ["Connection: close"]
        body: plain
    steps:
      - respond_with: pieces
        expect:
          headers: ["Transfer-Encoding: chunked"]
          header_lines: {Set-Cookie: 2}
          body_size: 5000
          body_of: pieces
          http_version: HTTP/1.1
          connection_close: false
          elapsed: {max: 4s}
      - respond_with: plain
        expect:
          headers_absent: [Transfer-Encoding]
          connection_close: true
          same_as: {step: 1, headers: [Content-Type]}
  - id: behaviors-cut-short
    title: A response that is cut short fails the request
    level: must
    responses:
      cut:
        body: "0123456789"
        truncate_after: 4
    steps:
      - respond_with: cut
        expect:
          must_fail: true
          forwarded_count: 1
  - id: behaviors-not-cut-short
    title: A complete response does not satisfy must_fail
    level: must
    steps:
      - expect:
          must_fail: true
`

func TestBehaviorExpectations(t *testing.T) {
	run := mustRun(t, Options{Target: startOrigin(t).String()}, loadGroup(t, suiteName, "behaviors", behaviorsGroup))
	checkOutcomes(t, run, map[string]results.Outcome{
		"behaviors-request-content": results.Pass,
		"behaviors-response-shape":  results.Pass,
		"behaviors-cut-short":       results.Pass,
		"behaviors-not-cut-short":   results.Fail,
	})
}

func TestContent(t *testing.T) {
	if content(&testdef.Step{}) != nil {
		t.Error("a step with no content was given a body")
	}
	if _, sized := content(&testdef.Step{Body: stepTestID}).(*strings.Reader); !sized {
		t.Error("content of a known length must keep it, so that it is declared")
	}
	if _, hidden := content(&testdef.Step{Body: stepTestID, Chunked: true}).(unsized); !hidden {
		t.Error("chunked content must not reveal its length")
	}
}

func TestAlternateTargets(t *testing.T) {
	originURL := startOrigin(t)
	elsewhere := startProxy(t, originURL, proto.H2C)
	// h1 goes to an address nothing answers at, so only a request sent to the alternate can pass
	run := mustRun(t, Options{
		Target:        nowhereURL,
		OriginControl: originURL.String(),
		Alternates:    map[proto.Proto]string{proto.H2C: elsewhere},
		Protocols:     []proto.Proto{proto.H2C},
	}, oneTest())
	if len(run.Results) != single || run.Results[first].Outcome != results.Pass {
		t.Errorf("results through the alternate address = %+v", run.Results)
	}
	if _, err := New(Options{Target: elsewhere, Alternates: map[proto.Proto]string{proto.H2C: "://"}}); err == nil {
		t.Error("an alternate that is not a URL was accepted")
	}
	if _, err := New(Options{Target: elsewhere, Alternates: map[proto.Proto]string{proto.H2C: "https://127.0.0.1:1"}, Protocols: []proto.Proto{proto.H2C}}); err == nil {
		t.Error("h2c over an https alternate was accepted")
	}
}

func TestRootsVerifyAnHTTPSTarget(t *testing.T) {
	originURL := startOrigin(t)
	ts := httptest.NewUnstartedServer(httputil.NewSingleHostReverseProxy(originURL))
	ts.EnableHTTP2 = true
	ts.StartTLS()
	t.Cleanup(ts.Close)
	roots := x509.NewCertPool()
	roots.AddCert(ts.Certificate())
	trusting := Options{Target: ts.URL, OriginControl: originURL.String(), Protocols: []proto.Proto{proto.H2}, Roots: roots}
	if run := mustRun(t, trusting, oneTest()); run.Results[first].Outcome != results.Pass {
		t.Errorf("a target whose authority is trusted gave %+v", run.Results[first])
	}
	// without those roots the same certificate is one nobody vouches for, and every request fails
	trusting.Roots = x509.NewCertPool()
	if run := mustRun(t, trusting, oneTest()); run.Results[first].Outcome == results.Pass {
		t.Error("a certificate from an authority that is not trusted was accepted")
	}
}

const crossGroup = `group: cross
title: Steps sent over another protocol
refs: [RFC9110#9.3.1]
tests:
  - id: cross-protocol-step
    title: A step can be sent over another protocol than its test runs on
    level: must
    steps:
      - over: h2c
        expect: {status: 200, http_version: HTTP/2.0, forwarded: true}
      - expect: {status: 200, http_version: HTTP/1.1, forwarded: true}
      - over: h1
        expect: {status: 200, http_version: HTTP/1.1}
`

func TestStepOverAnotherProtocol(t *testing.T) {
	originURL := startOrigin(t)
	tests := loadGroup(t, suiteName, "cross", crossGroup)
	both := Options{Target: startProxy(t, originURL, proto.H2C), OriginControl: originURL.String(), Protocols: []proto.Proto{proto.H1, proto.H2C}}
	run := mustRun(t, both, tests)
	if run.Results[first].ClientProto != string(proto.H1) || run.Results[first].Outcome != results.Pass {
		t.Errorf("with both protocols tested: %+v", run.Results[first])
	}
	// a target that is not being tested over the other protocol cannot run the test at all
	both.Protocols = []proto.Proto{proto.H1}
	alone := mustRun(t, both, tests)
	if got := alone.Results[first]; got.Outcome != results.Skipped || !strings.Contains(strings.Join(got.Messages, " "), "sent over h2c") {
		t.Errorf("with one protocol tested: %+v", got)
	}
}

func TestRawResponseOverAnotherOriginProtocol(t *testing.T) {
	raw := &testdef.Test{Responses: map[string]*testdef.Response{"odd": {Raw: "HTTP/1.0 200 OK\r\n\r\n"}}}
	plain := &testdef.Test{}
	overH2 := protocol.Log{{Proto: string(proto.H1)}, {Proto: string(proto.H2C)}}
	if got := unsuitedOrigin(raw, overH2); got != string(proto.H2C) {
		t.Errorf("a raw response reached over h2c was judged: %q", got)
	}
	if unsuitedOrigin(raw, overH2[:single]) != "" || unsuitedOrigin(raw, nil) != "" || unsuitedOrigin(plain, overH2) != "" {
		t.Error("a test the origin can answer as written was set aside")
	}
}

const rawGroup = `group: raw
title: Requests written as bytes
refs: [RFC9110#9.3.1]
protocols: [h1]
tests:
  - id: raw-request-and-reply
    title: A raw request reaches the origin, and its reply is read strictly
    level: must
    responses:
      plain:
        headers: ["X-Mecone-Field: kept"]
        body: read without forgiving
    steps:
      - raw: "GET ${test_path}/a?b=1 HTTP/1.1\r\nHost: ${host}\r\nMecone-Step: ${step}\r\nX-Sent: by hand\r\n\r\n"
        expect:
          status: 200
          body: read without forgiving
          headers: ["X-Mecone-Field: kept"]
          http_version: HTTP/1.1
          connection_close: false
          well_formed: true
          forwarded_target: /a?b=1
          forwarded_headers: ["X-Sent: by hand"]
  - id: raw-pipelined
    title: Two requests written back to back are each answered, in order
    level: must
    responses:
      plain:
        body: one reply each
    steps:
      - raw:
          - "GET ${test_path}/first HTTP/1.1\r\nHost: ${host}\r\nMecone-Step: ${step}\r\n\r\n"
          - "HEAD ${test_path}/second HTTP/1.1\r\nHost: ${host}\r\nMecone-Step: ${step}\r\nConnection: close\r\n\r\n"
        expect:
          well_formed: true
          connection_close: true
          forwarded_count: 2
          replies:
            - {status: 200, body: one reply each}
            - {status: 200, body: ""}
  - id: raw-malformed
    title: A request that is not HTTP gets no forwarding and a 400
    level: must
    steps:
      - raw: "this is not a request\r\n\r\n"
        expect:
          status: 400
          forwarded: false
  - id: raw-wrong-reply-count
    title: Expecting more replies than requests is reported
    level: must
    steps:
      - raw: "GET ${test_path} HTTP/1.1\r\nHost: ${host}\r\nMecone-Step: ${step}\r\n\r\n"
        expect:
          replies:
            - {status: 200}
            - {status: 200}
  - id: raw-unanswered
    title: A request the peer never answers fails its step
    level: must
    steps:
      - raw: "GET ${test_path} HTTP/1.1\r\nHost: ${host}\r\n"
        expect:
          status: 200
`

func TestRawSteps(t *testing.T) {
	restore := rawTimeout
	rawTimeout = time.Second
	t.Cleanup(func() { rawTimeout = restore })
	run := mustRun(t, Options{Target: startOrigin(t).String()}, loadGroup(t, suiteName, "raw", rawGroup))
	checkOutcomes(t, run, map[string]results.Outcome{
		"raw-request-and-reply": results.Pass,
		"raw-pipelined":         results.Pass,
		"raw-malformed":         results.Pass,
		"raw-wrong-reply-count": results.Fail,
		"raw-unanswered":        results.Fail,
	})
	for _, r := range run.Results {
		if r.Steps[first].Method != rawMethod {
			t.Errorf("%s: step recorded as %q", r.ID, r.Steps[first].Method)
		}
	}
}

func TestRawOverTLSAndUnreachable(t *testing.T) {
	originURL := startOrigin(t)
	ts := httptest.NewTLSServer(httputil.NewSingleHostReverseProxy(originURL))
	t.Cleanup(ts.Close)
	base, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ts.Certificate())
	step := &testdef.Step{Raw: testdef.RawRequests{"GET /_mecone/v2/info HTTP/1.1\r\nHost: ${host}\r\nConnection: close\r\n\r\n"}}
	step.Raw[first] = strings.ReplaceAll(step.Raw[first], `\r\n`, "\r\n")
	secure := link{base: base, tls: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	if obs := secure.send(t.Context(), stepTestID, single, step); obs.Err != nil || obs.Status != http.StatusOK || !obs.Close {
		t.Errorf("a raw request over TLS: %+v", obs)
	}
	nowhere, err := url.Parse(nowhereURL)
	if err != nil {
		t.Fatal(err)
	}
	if obs := (link{base: nowhere}).send(t.Context(), stepTestID, single, step); obs.Err == nil {
		t.Error("a raw request to nothing reported no error")
	}
}

func TestRawContentLengthIsCounted(t *testing.T) {
	counted := rawRequests([]string{"POST / HTTP/1.1\r\nContent-Length: ${content_length}\r\n\r\n${pause:10ms}${test_path}!"}, protocol.Scope{TestPath: scopedPath})
	if got := string(counted[first].Parts[first].Bytes); !strings.Contains(got, "Content-Length: 5\r\n") {
		t.Errorf("counted request = %q", got)
	}
	headless := rawRequests([]string{"no header section ends here ${content_length}"}, protocol.Scope{})
	if got := string(headless[first].Parts[first].Bytes); !strings.Contains(got, protocol.ContentLengthMark) {
		t.Errorf("a request with no content to count = %q", got)
	}
}

func TestRawRequestsAndObservations(t *testing.T) {
	reqs := rawRequests([]string{"HEAD ${test_path} HTTP/1.1\r\n${pause:10ms}\r\n", "a${pause:never}b"}, protocol.Scope{TestPath: scopedPath})
	if reqs[first].Method != http.MethodHead || len(reqs[first].Parts) != minIsolated || string(reqs[first].Parts[first].Bytes) != "HEAD /t/x HTTP/1.1\r\n" {
		t.Errorf("rendered request = %+v", reqs[first])
	}
	// a pause that does not parse is sent as it was written; validation is what rejects it
	if len(reqs[single].Parts) != single || !strings.Contains(string(reqs[single].Parts[first].Bytes), "pause:never") {
		t.Errorf("unparseable request = %+v", reqs[single])
	}
	cut := rawObservation(rawhttp.Result{Replies: []rawhttp.Reply{{Status: http.StatusOK, Violations: []string{"v"}}}, Extra: single})
	if !errors.Is(cut.Err, errIncomplete) || len(cut.Violations) != single || cut.Extra != single {
		t.Errorf("an incomplete reply was observed as %+v", cut)
	}
	if none := rawObservation(rawhttp.Result{}); !errors.Is(none.Err, errNoReply) {
		t.Errorf("no reply was observed as %+v", none)
	}
}

const framesGroup = `group: frames
title: Requests written as frames
refs: [RFC9110#9.3.1]
protocols: [h2c]
tests:
  - id: frames-request-and-response
    title: A request written as frames is answered, and the connection's housekeeping is seen
    level: must
    responses:
      plain:
        body: answered over HTTP/2
    steps:
      - frames:
          - {type: ping}
          - {type: 255, payload: "ignored"}
          - {type: headers, stream: 1, request: POST, fields: ["x-sent: by hand"]}
          - {type: data, stream: 1, data: "hello", end_stream: true}
        expect:
          status: 200
          body: answered over HTTP/2
          http_version: HTTP/2.0
          forwarded_method: POST
          forwarded_body: hello
          forwarded_headers: ["X-Sent: by hand"]
          h2: {settings_acked: true, ping_acked: true, no_push: true}
  - id: frames-malformed-request
    title: A request with an uppercase field name is rejected and not forwarded
    level: must
    steps:
      - frames:
          - {type: headers, stream: 1, request: GET, end_stream: true, fields: ["Upper-Case: 1"]}
        expect:
          forwarded: false
          h2: {rejected: true, stream_error: [PROTOCOL_ERROR]}
  - id: frames-connection-error
    title: A WINDOW_UPDATE of zero on the connection ends it
    level: must
    steps:
      - frames:
          - {type: window_update, value: 0}
        expect:
          h2: {connection_error: [PROTOCOL_ERROR]}
  - id: frames-bad-preface
    title: A connection that does not open with the preface is ended
    level: must
    steps:
      - preface: "PRI * HTTP/2.0\r\n\r\nXX\r\n\r\n"
        expect:
          h2: {rejected: true}
  - id: frames-expectation-not-met
    title: An ordinary request is not a rejected one
    level: must
    steps:
      - frames:
          - {type: headers, stream: 1, request: GET, end_stream: true}
          - {type: settings, settings: [{id: 2, value: 0}], pause: 10ms}
          - {type: priority, stream: 3, value: 1}
          - {type: rst_stream, stream: 5, value: 8}
          - {type: goaway, value: 0}
        expect:
          h2: {rejected: true, stream_error: [PROTOCOL_ERROR], connection_error: [PROTOCOL_ERROR], ping_acked: true}
`

func TestFrameSteps(t *testing.T) {
	restore := rawTimeout
	rawTimeout = time.Second
	t.Cleanup(func() { rawTimeout = restore })
	originURL := startOrigin(t)
	// the proxy here speaks HTTP/2 without TLS; the origin behind it is reached directly for control
	opts := Options{Target: startProxy(t, originURL, proto.H2C), OriginControl: originURL.String(), Protocols: []proto.Proto{proto.H2C}}
	run := mustRun(t, opts, loadGroup(t, suiteName, "frames", framesGroup))
	checkOutcomes(t, run, map[string]results.Outcome{
		"frames-request-and-response": results.Pass,
		"frames-malformed-request":    results.Pass,
		"frames-connection-error":     results.Pass,
		"frames-bad-preface":          results.Pass,
		"frames-expectation-not-met":  results.Fail,
	})
	for _, r := range run.Results {
		if r.Steps[first].Method != framesMethod {
			t.Errorf("%s: step recorded as %q", r.ID, r.Steps[first].Method)
		}
		if r.ID == "frames-expectation-not-met" && len(r.Messages) != framesUnmet {
			t.Errorf("unmet expectations = %q", r.Messages)
		}
	}
}

func TestFramesOverTLSAndUnreachable(t *testing.T) {
	originURL := startOrigin(t)
	ts := httptest.NewUnstartedServer(httputil.NewSingleHostReverseProxy(originURL))
	ts.EnableHTTP2 = true
	ts.StartTLS()
	t.Cleanup(ts.Close)
	base, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ts.Certificate())
	step := &testdef.Step{Frames: []*testdef.Frame{{Type: testdef.FrameHeaders, Stream: single, Request: http.MethodGet, EndStream: true, Flags: new(uint8(endBoth))}}}
	secure := link{base: base, tls: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	if obs := secure.send(t.Context(), stepTestID, single, step); obs.Err != nil || obs.Status != http.StatusNotFound || obs.Proto != protoHTTP2 {
		t.Errorf("frames over TLS: %+v", obs)
	}
	nowhere, err := url.Parse(nowhereURL)
	if err != nil {
		t.Fatal(err)
	}
	if obs := (link{base: nowhere}).send(t.Context(), stepTestID, single, step); obs.Err == nil {
		t.Error("frames to nothing reported no error")
	}
	// a peer that hangs up while frames are still being written
	closing := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closing.Close()
	gone, err := url.Parse(closing.URL)
	if err != nil {
		t.Fatal(err)
	}
	if obs := (link{base: gone}).send(t.Context(), stepTestID, single, step); obs.Err == nil {
		t.Error("frames to a closed listener reported no error")
	}
}

func TestFrameBuilding(t *testing.T) {
	no := false
	described := []*testdef.Frame{
		{Type: testdef.FrameHeaders, Stream: single, EndHeaders: &no, Fields: []string{":path: ${test_path}"}},
		{Type: testdef.FrameContinuation, Stream: single, EndStream: true, Fields: []string{"x: 1"}},
		{Type: testdef.FrameSettings, Ack: true},
		{Type: testdef.FrameHeaders, Stream: single},
		{Type: "0x10", Payload: new(opaque)},
		{Type: testdef.FrameGoAway},
	}
	frames, await := buildFrames(described, protocol.Scope{TestPath: scopedPath})
	if len(await) != single || await[first] != single {
		t.Errorf("awaited streams = %v", await)
	}
	if frames[first].Flags != none || frames[single].Flags != http2.FlagHeadersEndHeaders || frames[minIsolated].Flags != http2.FlagSettingsAck {
		t.Errorf("flags = %v, %v, %v", frames[first].Flags, frames[single].Flags, frames[minIsolated].Flags)
	}
	if frames[rawFrame].Type != http2.FrameType(unknownType) || string(frames[rawFrame].Payload) != opaque || len(frames[rawFrame+single].Payload) != goAwayLen {
		t.Errorf("unknown frame = %+v, goaway payload = %v", frames[rawFrame], frames[rawFrame+single].Payload)
	}
}

func TestFrameRepetitionAndNumbers(t *testing.T) {
	frames, _ := buildFrames([]*testdef.Frame{{Type: testdef.FramePing, Repeat: rawFrame}, {Type: testdef.FramePing}}, protocol.Scope{})
	if len(frames) != rawFrame+single {
		t.Errorf("%d frames built from one repeated and one not", len(frames))
	}
	if got := numberPayload(&testdef.Frame{Type: testdef.FrameData}); got != nil {
		t.Errorf("a frame that carries no number got the payload %v", got)
	}
}

// writeKeyPair makes a certificate for this machine's loopback address and writes it, with its
// key, where a server can load them.
func writeKeyPair(t *testing.T) (certFile, keyFile string, cert *x509.Certificate) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(single),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP(loopbackIP)},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile, keyFile = filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	writePEM(t, certFile, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	writePEM(t, keyFile, &pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	if cert, err = x509.ParseCertificate(der); err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile, cert
}

func writePEM(t *testing.T, file string, block *pem.Block) {
	t.Helper()
	if err := os.WriteFile(file, pem.EncodeToMemory(block), ownerOnly); err != nil {
		t.Fatal(err)
	}
}

// startHTTP3Origin starts an origin that serves HTTP/3, with a cleartext listener beside it for
// the control plane, and returns both addresses and the trust that verifies its certificate.
func startHTTP3Origin(t *testing.T) (h3URL, controlURL string, roots *x509.CertPool) {
	t.Helper()
	certFile, keyFile, cert := writeKeyPair(t)
	srv := origin.New(origin.Options{Listen: loopbackIP + ":0", H3Listen: loopbackIP + ":0", TLSCert: certFile, TLSKey: keyFile})
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); _ = srv.Serve(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	roots = x509.NewCertPool()
	roots.AddCert(cert)
	return "https://" + srv.H3Addr(), "http://" + srv.Addr(), roots
}

const http3Group = `group: three
title: Requests over HTTP/3
refs: [RFC9110#9.3.1]
protocols: [h3]
tests:
  - id: three-ordinary-request
    title: An ordinary request is answered over HTTP/3
    level: must
    responses:
      plain:
        body: answered over QUIC
    steps:
      - method: POST
        body: sent over QUIC
        expect:
          status: 200
          body: answered over QUIC
          http_version: HTTP/3.0
          forwarded_body: sent over QUIC
  - id: three-request-in-frames
    title: A request written as frames is answered over HTTP/3
    level: must
    responses:
      plain:
        body: answered over QUIC
    steps:
      - frames:
          - {type: headers, stream: 1, request: POST}
          - {type: data, stream: 1, data: "hello", end_stream: true}
        expect:
          status: 200
          body: answered over QUIC
          http_version: HTTP/3.0
          forwarded_body: hello
  - id: three-malformed-request
    title: A request with an uppercase field name is rejected over HTTP/3
    level: must
    steps:
      - frames:
          - {type: headers, stream: 1, request: GET, fields: ["Upper-Case: 1"]}
        expect:
          forwarded: false
          h2: {rejected: true}
`

func TestRequestsOverHTTP3(t *testing.T) {
	h3URL, controlURL, roots := startHTTP3Origin(t)
	opts := Options{Target: h3URL, OriginControl: controlURL, Protocols: []proto.Proto{proto.H3}, Roots: roots}
	run := mustRun(t, opts, loadGroup(t, suiteName, "three", http3Group))
	checkOutcomes(t, run, map[string]results.Outcome{
		"three-ordinary-request":  results.Pass,
		"three-request-in-frames": results.Pass,
		"three-malformed-request": results.Pass,
	})
}

func TestHTTP3RequestsFollowTheirStreams(t *testing.T) {
	reqs := http3Requests([]*testdef.Frame{
		{Type: testdef.FrameHeaders, Stream: mismatches, Request: http.MethodPost},
		{Type: testdef.FrameHeaders, Stream: single, Request: http.MethodGet},
		{Type: testdef.FrameData, Stream: mismatches, Data: opaque},
	}, protocol.Scope{TestPath: scopedPath})
	if len(reqs) != minIsolated || len(reqs[first].Parts) != minIsolated || string(reqs[first].Parts[single].Data) != opaque || len(reqs[single].Parts) != single {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestHTTP3Observations(t *testing.T) {
	code, unknown := uint64(messageError), uint64(unknownType)
	for name, tc := range map[string]struct {
		res  rawh3.Result
		want string
	}{
		"a reset stream":                {rawh3.Result{Replies: []rawh3.Reply{{Reset: &code}}}, "reset with H3_MESSAGE_ERROR"},
		"a connection closed in error":  {rawh3.Result{Replies: []rawh3.Reply{{}}, ConnError: &unknown, Closed: true}, "closed with H3 error 0x10"},
		"a connection that just closed": {rawh3.Result{Replies: []rawh3.Reply{{}}, Closed: true}, "closed with no response"},
		"a stream with no reply":        {rawh3.Result{Replies: []rawh3.Reply{{}}}, errNoReply.Error()},
		"no streams at all":             {rawh3.Result{}, errNoReply.Error()},
	} {
		if obs := http3Observation(tc.res); obs.Err == nil || !strings.Contains(obs.Err.Error(), tc.want) || obs.H2 == nil {
			t.Errorf("%s was observed as %v", name, obs.Err)
		}
	}
}

func TestFramesOverHTTP3ToNothing(t *testing.T) {
	nowhere, err := url.Parse("https://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	step := &testdef.Step{Frames: []*testdef.Frame{{Type: testdef.FrameHeaders, Stream: single, Request: http.MethodGet}}}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	away := link{base: nowhere, proto: proto.H3, tls: &tls.Config{MinVersion: tls.VersionTLS13}}
	if obs := away.send(ctx, stepTestID, single, step); obs.Err == nil || obs.H2 == nil {
		t.Errorf("frames over HTTP/3 to nothing: %+v", obs)
	}
}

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

// Package client implements the Mecone client role: it drives tests through the proxy under test,
// coordinates with the origin over the control plane, and judges the proxy's behavior.
package client

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/trickstercache/mecone/pkg/check"
	"github.com/trickstercache/mecone/pkg/proto"
	"github.com/trickstercache/mecone/pkg/protocol"
	"github.com/trickstercache/mecone/pkg/results"
	"github.com/trickstercache/mecone/pkg/testdef"
)

const (
	none               = 0
	first              = 0
	stepIncrement      = 1
	defaultConcurrency = 8
	defaultTimeout     = 30 * time.Second
	maxBody            = 16 << 20
	schemeHTTPS        = "https"
	// soloSlots is how many isolated jobs may run at once
	soloSlots        = 1
	defaultHTTPSPort = "443"
)

// How long an isolated test waits for the proxy to forward again, and how it asks.
var (
	recoveryLimit    = 30 * time.Second
	recoveryInterval = 250 * time.Millisecond
	recoveryProbe    = 2 * time.Second
)

// Options configures a Runner.
type Options struct {
	// Target is the base URL of the proxy under test.
	Target string
	// OriginControl is the origin's control-plane URL when the client can reach it directly;
	// empty sends control traffic through Target.
	OriginControl string
	// Alternates are base URLs for the protocols the proxy serves somewhere other than Target,
	// such as a listener of its own for h2c.
	Alternates map[proto.Proto]string
	// Roots, when set, is what an https address is verified against in place of the system's
	// certificate authorities: the authority that issued a managed target's certificate.
	Roots       *x509.CertPool
	Protocols   []proto.Proto
	Concurrency int
	Timeout     time.Duration
	// Insecure trusts whatever certificate an https target presents when first contacted, and
	// only that certificate from then on, instead of requiring one an authority vouches for.
	Insecure bool
}

// Runner executes tests against one proxy and origin pair.
type Runner struct {
	opts   Options
	target *url.URL
	// bases holds where each protocol that is not served at target is
	bases   map[proto.Proto]*url.URL
	control *Control
	// clients builds a client per test, so tests never share a connection to the proxy
	clients map[proto.Proto]*proto.Factory
}

// New validates o and builds a Runner.
func New(o Options) (*Runner, error) {
	opts := withDefaults(o)
	target, err := parseBase(opts.Target)
	if err != nil {
		return nil, fmt.Errorf("target: %w", err)
	}
	r := &Runner{opts: opts, target: target, bases: make(map[proto.Proto]*url.URL, len(opts.Alternates))}
	for p, base := range opts.Alternates {
		if r.bases[p], err = parseBase(base); err != nil {
			return nil, fmt.Errorf("target for %s: %w", p, err)
		}
	}
	if r.clients, err = r.newClients(); err != nil {
		return nil, err
	}
	hc, err := proto.NewClient(proto.H1, proto.ClientOptions{Timeout: opts.Timeout})
	if err != nil {
		return nil, err
	}
	if r.control, err = NewControl(cmp.Or(opts.OriginControl, opts.Target), hc); err != nil {
		return nil, fmt.Errorf("origin control: %w", err)
	}
	return r, nil
}

// base is where the proxy serves protocol p.
func (r *Runner) base(p proto.Proto) *url.URL {
	if alt, ok := r.bases[p]; ok {
		return alt
	}
	return r.target
}

// pin collects the certificates an https target presents, so that the run trusts exactly those.
// A cleartext target presents none and needs none.
func pin(target *url.URL, timeout time.Duration) (*proto.Pinned, error) {
	if target.Scheme != schemeHTTPS {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return proto.Pin(ctx, net.JoinHostPort(target.Hostname(), cmp.Or(target.Port(), defaultHTTPSPort)))
}

func withDefaults(o Options) Options {
	if len(o.Protocols) == none {
		o.Protocols = []proto.Proto{proto.H1}
	}
	if o.Concurrency <= none {
		o.Concurrency = defaultConcurrency
	}
	if o.Timeout <= none {
		o.Timeout = defaultTimeout
	}
	return o
}

// newClients builds a client factory per protocol, each trusting what its own address presents.
func (r *Runner) newClients() (map[proto.Proto]*proto.Factory, error) {
	clients := make(map[proto.Proto]*proto.Factory, len(r.opts.Protocols))
	for _, p := range r.opts.Protocols {
		base := r.base(p)
		if err := p.CheckScheme(base.Scheme); err != nil {
			return nil, err
		}
		copts, err := r.clientOptions(base)
		if err != nil {
			return nil, err
		}
		if clients[p], err = proto.NewFactory(p, copts); err != nil {
			return nil, err
		}
	}
	return clients, nil
}

func (r *Runner) clientOptions(base *url.URL) (proto.ClientOptions, error) {
	copts := proto.ClientOptions{Timeout: r.opts.Timeout}
	if r.opts.Roots != nil && base.Scheme == schemeHTTPS {
		copts.Pinned = &proto.Pinned{Roots: r.opts.Roots}
		return copts, nil
	}
	if !r.opts.Insecure {
		return copts, nil
	}
	pinned, err := pin(base, r.opts.Timeout)
	if err != nil {
		return copts, fmt.Errorf("target: reading its certificate: %w", err)
	}
	copts.Pinned = pinned
	return copts, nil
}

// link is how one test reaches the proxy: connections of its own, and the address its protocol
// is served at.
type link struct {
	hc   *http.Client
	base *url.URL
	// tls is how a raw step, which dials for itself, verifies an https proxy
	tls *tls.Config
	// proto is the protocol the link speaks, which decides how a step's frames are written
	proto proto.Proto
	// others holds the links for steps the test sends over some other protocol
	others map[proto.Proto]link
}

// linkFor opens the connections a test needs: its own protocol's, and one more set for each
// other protocol a step asks to be sent over. A protocol the target is not tested over has no
// address to send to, which the caller reports as a skipped test.
func (r *Runner) linkFor(p proto.Proto, steps []*testdef.Step) (link, error) {
	via := link{hc: r.clients[p].Client(), base: r.base(p), tls: r.clients[p].TLSConfig(), proto: p, others: make(map[proto.Proto]link)}
	for i, s := range steps {
		if err := r.open(via.others, p, s.Over); err != nil {
			return via, fmt.Errorf("step %d %w", i+stepIncrement, err)
		}
	}
	return via, nil
}

// open adds a link for a protocol a step is sent over, unless it is the test's own, already
// open, or not one the step asked for.
func (r *Runner) open(others map[proto.Proto]link, own, over proto.Proto) error {
	if _, opened := others[over]; over == "" || over == own || opened {
		return nil
	}
	f, tested := r.clients[over]
	if !tested {
		return fmt.Errorf("is sent over %s, which this target is not being tested over", over)
	}
	others[over] = link{hc: f.Client(), base: r.base(over)}
	return nil
}

// over is the link a step is sent on: the test's own, unless the step names another protocol.
func (via link) over(p proto.Proto) link {
	if other, ok := via.others[p]; ok {
		return other
	}
	return via
}

func (via link) close() {
	proto.Release(via.hc)
	for _, other := range via.others {
		proto.Release(other.hc)
	}
}

type job struct {
	test   *testdef.Test
	proto  proto.Proto
	done   chan struct{}
	result results.Result
	// isolated jobs run one at a time, after every ordinary job has finished
	isolated bool
}

// gate decides when a job may start. Ordinary jobs share a bounded number of slots. Isolated
// jobs wait until no ordinary job is left and then run one at a time, so whatever they do to the
// proxy cannot spill into another test's exchange.
type gate struct {
	slots chan struct{}
	quiet chan struct{}
	solo  chan struct{}
}

func newGate(concurrency int) *gate {
	return &gate{slots: make(chan struct{}, concurrency), quiet: make(chan struct{}), solo: make(chan struct{}, soloSlots)}
}

// ordinary blocks until an ordinary job may run and returns what to call when it has; ok is
// false when the run was canceled first.
func (g *gate) ordinary(ctx context.Context) (leave func(), ok bool) {
	return take(ctx, g.slots)
}

// alone is ordinary for an isolated job: it waits for every ordinary job to finish, then for the
// isolated job before it.
func (g *gate) alone(ctx context.Context) (leave func(), ok bool) {
	select {
	case <-g.quiet:
		return take(ctx, g.solo)
	case <-ctx.Done():
		return nil, false
	}
}

func take(ctx context.Context, slot chan struct{}) (leave func(), ok bool) {
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, true
	case <-ctx.Done():
		return nil, false
	}
}

// enter is how a job waits its turn: alone when it is isolated, among the others when it is not.
func (j *job) enter(ctx context.Context, g *gate) (leave func(), ok bool) {
	if j.isolated {
		return g.alone(ctx)
	}
	return g.ordinary(ctx)
}

func jobKey(id string, p proto.Proto) string {
	return id + "|" + string(p)
}

// Run executes every test over every configured protocol and returns the results in a stable order.
func (r *Runner) Run(ctx context.Context, tests []*testdef.Test) (*results.Run, error) {
	if err := r.handshake(ctx); err != nil {
		return nil, err
	}
	run := &results.Run{Target: r.opts.Target, Started: time.Now().UTC()}
	for _, p := range r.opts.Protocols {
		run.Protocols = append(run.Protocols, string(p))
	}
	run.Results = r.execute(ctx, tests)
	run.Finished = time.Now().UTC()
	return run, nil
}

func (r *Runner) handshake(ctx context.Context) error {
	info, err := r.control.Info(ctx)
	if err != nil {
		return fmt.Errorf("origin handshake: %w", err)
	}
	if info.Protocol != protocol.Version {
		return fmt.Errorf("origin speaks control protocol v%d; this client speaks v%d", info.Protocol, protocol.Version)
	}
	return nil
}

func (r *Runner) plan(tests []*testdef.Test) ([]*job, map[string]*job) {
	jobs := make([]*job, none, len(tests)*len(r.opts.Protocols))
	byKey := make(map[string]*job, cap(jobs))
	isolated := isolatedTests(tests)
	for _, p := range r.opts.Protocols {
		for _, t := range tests {
			j := &job{test: t, proto: p, done: make(chan struct{}), isolated: isolated[t.ID]}
			jobs = append(jobs, j)
			byKey[jobKey(t.ID, p)] = j
		}
	}
	return jobs, byKey
}

// isolatedTests names the tests that run by themselves: the disruptive ones, and every test that
// requires one of those, which could not start before them anyway.
func isolatedTests(tests []*testdef.Test) map[string]bool {
	byID := make(map[string]*testdef.Test, len(tests))
	for _, t := range tests {
		byID[t.ID] = t
	}
	isolated := make(map[string]bool, len(tests))
	for _, t := range tests {
		isolated[t.ID] = dependsOnDisruption(t, byID, isolated)
	}
	return isolated
}

func dependsOnDisruption(t *testdef.Test, byID map[string]*testdef.Test, known map[string]bool) bool {
	if known[t.ID] || t.Disruptive() {
		return true
	}
	for _, dep := range t.Requires {
		// requirements were checked for cycles when the suites loaded, so this cannot recurse forever
		if d, ok := byID[dep]; ok && dependsOnDisruption(d, byID, known) {
			return true
		}
	}
	return false
}

func countOrdinary(jobs []*job) int {
	var n int
	for _, j := range jobs {
		if !j.isolated {
			n++
		}
	}
	return n
}

func (r *Runner) execute(ctx context.Context, tests []*testdef.Test) []results.Result {
	jobs, byKey := r.plan(tests)
	g := newGate(r.opts.Concurrency)
	var wg, ordinary sync.WaitGroup
	ordinary.Add(countOrdinary(jobs))
	for _, j := range jobs {
		wg.Go(func() {
			defer close(j.done)
			j.result = r.schedule(ctx, j, byKey, g)
			if !j.isolated {
				ordinary.Done()
			}
		})
	}
	wg.Go(func() {
		ordinary.Wait()
		close(g.quiet)
	})
	wg.Wait()
	out := make([]results.Result, len(jobs))
	for i, j := range jobs {
		out[i] = j.result
	}
	return out
}

func (r *Runner) schedule(ctx context.Context, j *job, byKey map[string]*job, g *gate) results.Result {
	t := j.test
	res := results.Result{
		ID: t.ID, Suite: t.Suite, Group: t.Group, Level: string(t.Level), Refs: slices.Clone(t.Refs),
		ClientProto: string(j.proto),
	}
	if !t.RunsOver(j.proto) {
		return res.With(results.Skipped, "not applicable over "+string(j.proto))
	}
	// Dependencies are awaited before taking a slot, so a blocked job never holds a slot they need.
	for _, dep := range t.Requires {
		d, ok := byKey[jobKey(dep, j.proto)]
		if !ok {
			return res.With(results.Skipped, "requires "+dep+", which was not selected")
		}
		<-d.done
		if d.result.Outcome != results.Pass {
			return res.With(results.Skipped, fmt.Sprintf("requires %s, which did not pass (%s)", dep, d.result.Outcome))
		}
	}
	leave, ok := j.enter(ctx, g)
	if !ok {
		return res.With(results.Error, "canceled before start")
	}
	defer leave()
	r.settle(ctx, j)
	start := time.Now()
	res = r.exercise(ctx, res, t, j.proto)
	res.DurationMS = time.Since(start).Milliseconds()
	return res
}

// settle gives the proxy time to get over the isolated test before this one, when there was one.
func (r *Runner) settle(ctx context.Context, j *job) {
	if j.isolated {
		r.awaitForwarding(ctx, j.proto)
	}
}

// awaitForwarding holds an isolated test back until the proxy is forwarding again. The isolated
// test before it may have made the origin fail, and a proxy that has just seen that can refuse to
// contact the origin for a while; a test that started inside that window would be judging the
// last test's aftermath. It gives up after recoveryLimit and lets the test run regardless.
func (r *Runner) awaitForwarding(ctx context.Context, p proto.Proto) {
	via := link{hc: r.clients[p].Client(), base: r.base(p)}
	defer proto.Release(via.hc)
	deadline := time.Now().Add(recoveryLimit)
	for !forwards(ctx, via) {
		if time.Now().After(deadline) || !sleep(ctx, recoveryInterval) {
			return
		}
	}
}

// forwards asks the proxy for the origin's info document, which it can only produce by
// contacting the origin. Any answer short of a server error counts.
func forwards(ctx context.Context, via link) bool {
	pctx, cancel := context.WithTimeout(ctx, recoveryProbe)
	defer cancel()
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, joinPath(via.base, protocol.InfoPath).String(), http.NoBody)
	if err != nil {
		return false
	}
	resp, err := via.hc.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode < http.StatusInternalServerError
}

func (r *Runner) exercise(ctx context.Context, res results.Result, t *testdef.Test, p proto.Proto) results.Result {
	// Each run gets a fresh test ID so concurrent runs of the same test never share origin state.
	id := protocol.NewID()
	if err := r.control.PutScript(ctx, id, t.Script()); err != nil {
		return res.With(results.Error, "uploading script: "+err.Error())
	}
	defer func() { _ = r.control.DeleteScript(context.WithoutCancel(ctx), id) }()
	// the test gets connections of its own and gives them up when it ends, so a request the
	// proxy never answers, or a connection it leaves unusable, can only hurt the test that used it
	via, err := r.linkFor(p, t.Steps)
	if err != nil {
		return res.With(results.Skipped, err.Error())
	}
	defer via.close()
	obs := via.sendSteps(ctx, id, t.Steps)
	if ctx.Err() != nil {
		return res.With(results.Error, "canceled")
	}
	log, err := r.control.Log(ctx, id)
	if err != nil {
		return res.With(results.Error, "fetching origin log: "+err.Error())
	}
	if len(log) > none {
		res.OriginProto = log[first].Proto
	}
	if p := unsuitedOrigin(t, log); p != "" {
		return res.With(results.Skipped, "the origin sends bytes of its own in this test, which needs an HTTP/1.x connection from the proxy; this one came over "+p)
	}
	res.Steps = stepRecords(t.Steps, obs, log)
	fails := check.Evaluate(t, obs, log)
	msgs := make([]string, len(fails))
	for i, f := range fails {
		msgs[i] = f.String()
	}
	return res.With(check.Verdict(fails), msgs...)
}

func (via link) sendSteps(ctx context.Context, id string, steps []*testdef.Step) []check.Observation {
	obs := make([]check.Observation, len(steps))
	for i := first; i < len(steps); {
		i = via.sendStepGroup(ctx, id, steps, obs, i)
	}
	return obs
}

func (via link) sendStepGroup(ctx context.Context, id string,
	steps []*testdef.Step, obs []check.Observation, i int,
) int {
	s := steps[i]
	if s.IsWait() {
		if sendWait(ctx, s) {
			return i + stepIncrement
		}
		return len(steps)
	}
	if s.Parallel {
		end := parallelEnd(steps, i)
		via.sendParallel(ctx, id, steps, obs, i, end)
		return end
	}
	obs[i] = via.send(ctx, id, i+stepIncrement, s)
	return i + stepIncrement
}

func sendWait(ctx context.Context, step *testdef.Step) bool {
	return sleep(ctx, time.Duration(*step.Wait))
}

func parallelEnd(steps []*testdef.Step, start int) int {
	end := start
	for end < len(steps) && !steps[end].IsWait() && steps[end].Parallel {
		end++
	}
	return end
}

func (via link) sendParallel(ctx context.Context, id string,
	steps []*testdef.Step, obs []check.Observation, start, end int,
) {
	var wg sync.WaitGroup
	for n := start; n < end; n++ {
		wg.Go(func() { obs[n] = via.send(ctx, id, n+stepIncrement, steps[n]) })
	}
	wg.Wait()
}

func (via link) send(ctx context.Context, id string, n int, s *testdef.Step) check.Observation {
	if s.IsRaw() {
		return via.sendRaw(ctx, id, n, s)
	}
	if s.WritesFrames() {
		return via.sendFrames(ctx, id, n, s)
	}
	var obs check.Observation
	var start time.Time
	trace := &httptrace.ClientTrace{
		Got1xxResponse: func(code int, _ textproto.MIMEHeader) error {
			obs.Interim = append(obs.Interim, code)
			return nil
		},
		GotConn:              func(info httptrace.GotConnInfo) { obs.Reused = info.Reused },
		GotFirstResponseByte: func() { obs.TTFB = time.Since(start) },
	}
	use := via.over(s.Over)
	req, err := request(httptrace.WithClientTrace(ctx, trace), use.base, id, n, s)
	if err != nil {
		obs.Err = err
		return obs
	}
	start = time.Now()
	resp, err := use.hc.Do(req)
	if err != nil {
		obs.Err = err
		return obs
	}
	defer func() { _ = resp.Body.Close() }()
	obs.Status, obs.Header, obs.Proto, obs.Close = resp.StatusCode, resp.Header, resp.Proto, resp.Close
	if len(resp.TransferEncoding) > none {
		// the transport takes this field out of the header once it has acted on it; tests still
		// need to see whether the proxy sent it
		obs.Header.Set("Transfer-Encoding", strings.Join(resp.TransferEncoding, ", "))
	}
	obs.Body, err = io.ReadAll(io.LimitReader(resp.Body, maxBody))
	obs.Total = time.Since(start)
	if err != nil {
		obs.Err = fmt.Errorf("reading response body: %w", err)
	}
	obs.Trailer = resp.Trailer
	return obs
}

// request builds the request a step sends: its URL, content, fields and trailers.
func request(ctx context.Context, base *url.URL, id string, n int, s *testdef.Step) (*http.Request, error) {
	u, err := stepURL(base, id, s)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, cmp.Or(s.Method, http.MethodGet), u.String(), content(s))
	if err != nil {
		return nil, err
	}
	scope := protocol.Scope{Now: time.Now(), TestPath: protocol.TestPath(id, "")}
	for _, line := range s.Headers {
		name, value, _ := protocol.SplitLine(line)
		req.Header.Add(name, protocol.ExpandIn(value, scope))
	}
	if host := req.Header.Get("Host"); host != "" {
		req.Host = host
		req.Header.Del("Host")
	}
	req.Header.Set(protocol.HeaderStep, strconv.Itoa(n))
	for _, line := range s.Trailers {
		name, value, _ := protocol.SplitLine(line)
		if req.Trailer == nil {
			req.Trailer = make(http.Header)
		}
		req.Trailer.Add(name, protocol.ExpandIn(value, scope))
	}
	return req, nil
}

// unsized hides how long content is, so the transport sends it without declaring a length.
type unsized struct {
	io.Reader
}

// content is what a step sends as its request content, or nil when it sends none.
func content(s *testdef.Step) io.Reader {
	var body io.Reader
	switch {
	case s.BodySize > none:
		body = bytes.NewReader(protocol.ResponseBody(protocol.Response{BodySize: s.BodySize}))
	case s.Body != "":
		body = strings.NewReader(s.Body)
	default:
		return nil
	}
	if s.Chunked {
		return unsized{body}
	}
	return body
}

// stepURL is where a step's request goes. The step's path is sent exactly as the test wrote it,
// percent-encoding, repeated slashes and dot segments included, since what a proxy does with
// those is one of the things being tested.
func stepURL(base *url.URL, id string, s *testdef.Step) (*url.URL, error) {
	// a path or query too long to write out is written as a template
	scope := protocol.Scope{Now: time.Now(), TestPath: protocol.TestPath(id, "")}
	written, err := url.Parse(strings.TrimSuffix(base.EscapedPath(), "/") + protocol.TestPath(id, protocol.ExpandIn(s.Path, scope)))
	if err != nil {
		return nil, err
	}
	// only scheme, user and host carry over from the base, so its query and fragment never leak in
	return &url.URL{
		Scheme: base.Scheme, User: base.User, Host: base.Host,
		Path: written.Path, RawPath: written.RawPath, RawQuery: protocol.ExpandIn(s.Query, scope),
	}, nil
}

// unsuitedOrigin names the protocol the proxy used to reach the origin when a test cannot be
// judged over it: a raw response can only be written to an HTTP/1.x connection, so over anything
// else the origin never sent what the test is about.
func unsuitedOrigin(t *testdef.Test, log protocol.Log) string {
	if !t.NeedsHTTP1Origin() {
		return ""
	}
	for _, entry := range log {
		if entry.Proto != string(proto.H1) {
			return entry.Proto
		}
	}
	return ""
}

// stepRecords describes what each request step did; wait steps have nothing to report.
func stepRecords(steps []*testdef.Step, obs []check.Observation, log protocol.Log) []results.Step {
	out := make([]results.Step, none, len(steps))
	for i, o := range obs[:min(len(obs), len(steps))] {
		if steps[i].IsWait() {
			continue
		}
		out = append(out, stepRecord(i+stepIncrement, steps[i], o, log))
	}
	return out
}

func stepRecord(n int, s *testdef.Step, o check.Observation, log protocol.Log) results.Step {
	rec := results.Step{
		Step:      n,
		Method:    stepMethod(s),
		Path:      s.Path,
		Status:    o.Status,
		Forwarded: len(log.Step(n)) > none,
		Reused:    o.Reused,
		TTFBMS:    millis(o.TTFB),
		TotalMS:   millis(o.Total),
		Bytes:     len(o.Body),
	}
	if o.Err != nil {
		rec.Error = o.Err.Error()
	}
	return rec
}

// stepMethod is the method a step's record shows; a raw step may not have one worth the name.
func stepMethod(s *testdef.Step) string {
	if s.IsRaw() {
		return rawMethod
	}
	if s.WritesFrames() {
		return framesMethod
	}
	return cmp.Or(s.Method, http.MethodGet)
}

func millis(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

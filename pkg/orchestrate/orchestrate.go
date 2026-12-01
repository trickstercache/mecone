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

// Package orchestrate tests every target in a catalog, starting and stopping the proxies Mecone
// manages and keeping each target's origin, traffic and results separate from the others'.
package orchestrate

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/trickstercache/mecone/pkg/appinfo"
	"github.com/trickstercache/mecone/pkg/client"
	"github.com/trickstercache/mecone/pkg/config"
	"github.com/trickstercache/mecone/pkg/origin"
	"github.com/trickstercache/mecone/pkg/proto"
	"github.com/trickstercache/mecone/pkg/results"
	"github.com/trickstercache/mecone/pkg/target"
	"github.com/trickstercache/mecone/pkg/testdef"
)

const (
	unset         = ""
	none          = 0
	anyPort       = "0"
	nextPort      = 1
	shutdownGrace = 10 * time.Second
)

// Options configures a catalog run.
type Options struct {
	Config      *config.Config
	Tests       []*testdef.Test
	Protocols   []proto.Proto
	Concurrency int
	Timeout     time.Duration
	Insecure    bool
	// Exec runs the commands that manage targets; nil runs real ones.
	Exec target.Exec
	// Progress reports lifecycle milestones while targets start and stop.
	Progress func(string)
}

// Run tests every target in the catalog and returns one run per target, in catalog order. A
// target that cannot be started or reached is recorded as a failed run rather than ending the
// report, so one broken proxy never hides the results of the others.
func Run(ctx context.Context, o Options) (*results.Report, error) {
	if o.Config == nil || len(o.Config.Targets) == none {
		return nil, errors.New("the configuration defines no targets")
	}
	if len(o.Tests) == none {
		return nil, errors.New("no tests were selected")
	}
	rep := &results.Report{Tool: appinfo.Name, Version: appinfo.Version, Started: time.Now().UTC(), Notice: o.Config.Notice}
	runs := make([]*results.Run, len(o.Config.Targets))
	sem := make(chan struct{}, o.Config.TargetConcurrency())
	var wg sync.WaitGroup
	for i, t := range o.Config.Targets {
		wg.Go(func() { runs[i] = o.one(ctx, t, sem) })
	}
	wg.Wait()
	rep.Runs, rep.Finished = runs, time.Now().UTC()
	return rep, nil
}

func (o Options) one(ctx context.Context, t *config.Target, sem chan struct{}) *results.Run {
	run := newRun(t)
	select {
	case sem <- struct{}{}:
	case <-ctx.Done():
		run.Error, run.Finished = "canceled before start", time.Now().UTC()
		return run
	}
	defer func() { <-sem }()
	o.report(t.Name + ": starting tests")
	if err := o.test(ctx, t, run); err != nil {
		run.Error = err.Error()
		o.report(t.Name + ": " + err.Error())
	}
	run.Finished = time.Now().UTC()
	o.report(t.Name + ": done testing")
	return run
}

// newRun starts a target's record with what the catalog says about it, so a target that never
// starts is still identified in the report.
func newRun(t *config.Target) *results.Run {
	run := &results.Run{Name: t.Name, Label: t.Label, Version: t.TestedVersion(), Started: time.Now().UTC()}
	if t.Docker != nil {
		run.Image, run.Tag = t.Docker.Image, t.Docker.Tag
	}
	return run
}

// test gives the target its own origin, brings the proxy up, waits for the whole path to work,
// and runs the suites through it.
func (o Options) test(ctx context.Context, t *config.Target, run *results.Run) error {
	srv := origin.New(origin.Options{Listen: net.JoinHostPort(o.Config.ListenHost(), originPort(t))})
	if err := srv.Listen(); err != nil {
		return fmt.Errorf("origin: %w", err)
	}
	octx, stopOrigin := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { _ = srv.Serve(octx) })
	defer func() {
		stopOrigin()
		wg.Wait()
	}()

	v, err := o.vars(t, srv.Addr())
	if err != nil {
		return err
	}
	inst, err := target.Start(ctx, t, v, o.exec())
	if err != nil {
		return err
	}
	defer o.stop(ctx, t, inst)
	run.Digest = inst.Digest(ctx)
	if err := o.await(ctx, t, inst, v); err != nil {
		return err
	}
	return o.exercise(ctx, t, inst, srv.Addr(), run)
}

func (o Options) vars(t *config.Target, originAddr string) (target.Vars, error) {
	port, err := portOf(originAddr)
	if err != nil {
		return target.Vars{}, err
	}
	v := target.Vars{
		Name:       t.Name,
		ListenHost: config.LoopbackHost,
		OriginHost: cmp.Or(o.Config.Origin.Advertise, target.OriginHost(t)),
		OriginPort: port,
	}
	if !t.Managed() {
		return v, nil
	}
	if v.ListenPort, err = listenPort(t); err != nil {
		return v, fmt.Errorf("allocating a port for %s: %w", t.Name, err)
	}
	if v.H2CPort, err = extraPort(t, t.H2CListener, v.ListenPort+nextPort); err != nil {
		return v, fmt.Errorf("allocating an h2c port for %s: %w", t.Name, err)
	}
	if v.TLSPort, err = extraPort(t, t.TLSListener, v.ListenPort+nextPort+nextPort); err != nil {
		return v, fmt.Errorf("allocating a TLS port for %s: %w", t.Name, err)
	}
	v.H3 = t.H3Listener
	return v, nil
}

// listenPort is the port a managed target's main listener binds: the container's own when it
// joins a docker network, and otherwise any port free on this machine.
func listenPort(t *config.Target) (int, error) {
	if t.Docker != nil && t.Docker.JoinsNetwork() {
		return t.Docker.Port(), nil
	}
	return target.FreePort(config.LoopbackHost)
}

// extraPort is the port of a listener a target has beside its main one, or zero when it does not
// want that listener. Inside a docker network the ports are the container's own, so a fixed one
// above the main port is free; anywhere else a free port on this machine is found.
func extraPort(t *config.Target, wanted bool, networked int) (int, error) {
	switch {
	case !wanted:
		return none, nil
	case t.Docker != nil && t.Docker.JoinsNetwork():
		return networked, nil
	default:
		return target.FreePort(config.LoopbackHost)
	}
}

// originPort pins the origin's port when a target names one, which is how a proxy Mecone does not
// configure can be aimed at a known upstream address.
func originPort(t *config.Target) string {
	if t.Proxy != nil && t.Proxy.OriginPort > none {
		return strconv.Itoa(t.Proxy.OriginPort)
	}
	return anyPort
}

// controlHost is where the client reaches the origin it just started: the interface the origin
// bound, unless that is every interface, which is not an address anything can dial.
func (o Options) controlHost() string {
	if h := o.Config.ListenHost(); h != config.AllInterfaces {
		return h
	}
	return config.LoopbackHost
}

func (Options) await(ctx context.Context, t *config.Target, inst *target.Instance, v target.Vars) error {
	if err := target.WaitReady(ctx, inst.BaseURL, t.Probe(), v); err != nil {
		if logs := inst.Logs(ctx); logs != unset {
			return fmt.Errorf("%w; last output from the target:\n%s", err, logs)
		}
		return err
	}
	if t.Settle > none && !sleep(ctx, time.Duration(t.Settle)) {
		return ctx.Err()
	}
	return nil
}

func (o Options) exercise(ctx context.Context, t *config.Target, inst *target.Instance, originAddr string, run *results.Run) error {
	port, err := portOf(originAddr)
	if err != nil {
		return err
	}
	// a run that names no protocol is an HTTP/1.1 run
	asked := o.Protocols
	if len(asked) == none {
		asked = []proto.Proto{proto.H1}
	}
	protocols := reachable(t.TestedOver(asked), inst)
	if len(protocols) == none {
		return fmt.Errorf("none of the protocols asked for (%v) is one this target can be tested over (%v)", asked, t.Protocols)
	}
	r, err := client.New(client.Options{
		Target:        inst.BaseURL,
		Alternates:    inst.Alternates,
		Roots:         inst.Roots,
		OriginControl: "http://" + net.JoinHostPort(o.controlHost(), strconv.Itoa(port)),
		Protocols:     protocols,
		Concurrency:   o.Concurrency,
		Timeout:       o.Timeout,
		Insecure:      o.Insecure || (t.Proxy != nil && t.Proxy.Insecure),
	})
	if err != nil {
		return err
	}
	got, err := r.Run(ctx, o.Tests)
	if err != nil {
		return err
	}
	run.Target, run.Protocols, run.Results = got.Target, got.Protocols, got.Results
	return nil
}

// reachable keeps the protocols the target has somewhere to speak: a protocol that needs TLS is
// left out for a target with no TLS listener, so one catalog can ask for more than every target has.
func reachable(protocols []proto.Proto, inst *target.Instance) []proto.Proto {
	var out []proto.Proto
	for _, p := range protocols {
		base := inst.BaseURL
		if alt, ok := inst.Alternates[p]; ok {
			base = alt
		}
		scheme, _, _ := strings.Cut(base, "://")
		if p.CheckScheme(scheme) == nil {
			out = append(out, p)
		}
	}
	return out
}

func (o Options) stop(ctx context.Context, t *config.Target, inst *target.Instance) {
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownGrace)
	defer cancel()
	if err := inst.Stop(sctx); err != nil {
		o.report(t.Name + ": stopping: " + err.Error())
	}
}

func (o Options) exec() target.Exec {
	if o.Exec != nil {
		return o.Exec
	}
	return target.System()
}

func (o Options) report(msg string) {
	if o.Progress != nil {
		o.Progress(msg)
	}
}

func portOf(addr string) (int, error) {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return none, err
	}
	return strconv.Atoi(p)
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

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

package target

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/trickstercache/mecone/pkg/config"
	"github.com/trickstercache/mecone/pkg/testdef"
)

const (
	testName       = "proxy-one"
	imageTag       = "1.30.8"
	registryDigest = "sha256:8eb04fe3b385"
	localImageID   = "sha256:0123456789ab"
	testHost       = "127.0.0.1"
	testPort       = 18080
	testH2CPort    = 18081
	testTLSPort    = 18443
	testTLSURL     = "https://127.0.0.1:18443"
	certArg        = 2
	keyArg         = 4
	issuedFiles    = 3
	keyFile        = 1
	bundleFile     = 2
	originHost     = "origin.test"
	originPort     = 9000
	testWorkDir    = "/tmp/work"
	testFilePerm   = 0o600
	testBaseURL    = "http://127.0.0.1:18080"
	testPID        = 4242
	imageNginx     = "nginx"
	networkLab     = "lab"
	readyAfter     = 3
	renderedConf   = "/etc/proxy/proxy-one.conf"
	// exitBuffer lets a fake process report its exit without anyone waiting for it yet
	exitBuffer = 1

	first  = 0
	second = 1
	third  = 2
	// a container with files takes three commands to bring up: create, copy, start
	startCalls  = 3
	noSuchImage = "no such image"
	fromEnd     = 1
	once        = 1
)

const (
	readyTimeout    = 5 * time.Second
	shortTimeout    = 20 * time.Millisecond
	listenDirective = "listen ${LISTEN_PORT};"
)

func testVars() Vars {
	return Vars{
		Name:       testName,
		ListenHost: testHost,
		ListenPort: testPort,
		OriginHost: originHost,
		OriginPort: originPort,
		WorkDir:    testWorkDir,
		ConfigFile: "/etc/proxy.conf",
	}
}

type fakeRunning struct {
	pid     int
	mu      sync.Mutex
	signals []os.Signal
	exited  chan error
}

func newFakeRunning() *fakeRunning {
	return &fakeRunning{pid: testPID, exited: make(chan error, exitBuffer)}
}

func (f *fakeRunning) PID() int {
	return f.pid
}

func (f *fakeRunning) Signal(sig os.Signal) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.signals = append(f.signals, sig)
	select {
	case f.exited <- nil:
	default:
	}
	return nil
}

func (f *fakeRunning) Wait() error {
	return <-f.exited
}

func (f *fakeRunning) sent() []os.Signal {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.signals)
}

type fakeExec struct {
	mu      sync.Mutex
	calls   []Command
	out     []byte
	err     error
	running *fakeRunning
	// keepRunning models a stop command that does not actually stop the proxy.
	keepRunning bool
	// failOn names the one subcommand that fails, such as "start", when only that step should.
	failOn string
}

// Output models a stop command working: the process it manages exits, as a real one would.
func (f *fakeExec) Output(_ context.Context, c Command) ([]byte, error) {
	f.record(c)
	if f.running != nil && !f.keepRunning {
		select {
		case f.running.exited <- nil:
		default:
		}
	}
	if f.failOn != unset && (len(c.Args) == none || c.Args[first] != f.failOn) {
		return f.out, nil
	}
	return f.out, f.err
}

func (f *fakeExec) Start(_ context.Context, c Command) (Running, error) {
	f.record(c)
	if f.err != nil {
		return nil, f.err
	}
	if f.running == nil {
		f.running = newFakeRunning()
	}
	return f.running, nil
}

func (f *fakeExec) record(c Command) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, c)
}

func (f *fakeExec) seen() []Command {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func TestExpand(t *testing.T) {
	v := testVars()
	cases := map[string]string{
		"${NAME}":        testName,
		"${LISTEN_HOST}": testHost,
		"${LISTEN_PORT}": "18080",
		"${LISTEN_ADDR}": "127.0.0.1:18080",
		"${ORIGIN_HOST}": originHost,
		"${ORIGIN_PORT}": "9000",
		"${ORIGIN_URL}":  "http://origin.test:9000",
		"${WORKDIR}":     testWorkDir,
		"${CONFIG_FILE}": "/etc/proxy.conf",
		"${UNKNOWN}":     "${UNKNOWN}",
		listenDirective:  "listen 18080;",
	}
	for in, want := range cases {
		if got := v.Expand(in); got != want {
			t.Errorf("Expand(%q) = %q, want %q", in, got, want)
		}
	}
	if got := v.ExpandAll([]string{"${NAME}", "x"}); !slices.Equal(got, []string{testName, "x"}) {
		t.Errorf("ExpandAll = %v", got)
	}
	if v.ExpandAll(nil) != nil {
		t.Error("ExpandAll(nil) must stay nil")
	}
}

func TestFreePort(t *testing.T) {
	port, err := FreePort(testHost)
	if err != nil || port <= none {
		t.Fatalf("FreePort = %d, %v", port, err)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(testHost, "0"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ln.Close(); err != nil {
		t.Error(err)
	}
	if _, err := FreePort("no.such.host.invalid"); err == nil {
		t.Error("FreePort on an unusable host succeeded")
	}
}

func TestRenderFiles(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "src.conf")
	if err := os.WriteFile(source, []byte("from ${NAME} to ${ORIGIN_URL}"), testFilePerm); err != nil {
		t.Fatal(err)
	}
	v := testVars()
	v.WorkDir = t.TempDir()
	files := []config.File{
		{Source: "src.conf", Target: "/etc/proxy/${NAME}.conf"},
		{Content: "config at ${CONFIG_FILE}", Target: "/etc/proxy/extra.conf"},
	}
	out, got, err := renderFiles(files, v, dir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(v.WorkDir)
	if err != nil {
		t.Fatal(err)
	}
	facts := map[string]bool{
		"the first file is the config file":       got.ConfigFile == renderedConf,
		"the first target is the config file":     out[first].target == got.ConfigFile,
		"a source file has its templates filled":  string(out[first].content) == "from proxy-one to http://origin.test:9000",
		"inline content can name the config file": string(out[second].content) == "config at "+renderedConf,
		"rendering alone writes nothing here":     len(entries) == none,
	}
	for what, ok := range facts {
		if !ok {
			t.Errorf("not true: %s", what)
		}
	}
}

func TestWriteFiles(t *testing.T) {
	v := testVars()
	v.WorkDir = t.TempDir()
	out, _, err := renderFiles([]config.File{{Content: "port ${LISTEN_PORT}", Target: "etc/proxy.conf"}}, v, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// a relative target lands under the work directory, where the command runs
	want := filepath.Join(v.WorkDir, "etc/proxy.conf")
	if out[first].target != want {
		t.Fatalf("target = %q, want %q", out[first].target, want)
	}
	if err := writeFiles(out); err != nil {
		t.Fatal(err)
	}
	assertFile(t, want, "port 18080")
	// a file where a directory is needed, and a directory where the file goes, both fail
	blocked := []rendered{{target: filepath.Join(want, "under-a-file.conf")}}
	occupied := []rendered{{target: filepath.Dir(want)}}
	if writeFiles(blocked) == nil || writeFiles(occupied) == nil {
		t.Error("writing through a file, or onto a directory, reported success")
	}
}

func TestArchive(t *testing.T) {
	files := []rendered{
		{target: "/etc/proxy/proxy.conf", content: []byte("listen 18080;")},
		{target: "/etc/proxy/extra.conf", content: nil},
	}
	tarball, err := archive(files, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(bytes.NewReader(tarball))
	for _, want := range files {
		checkEntry(t, tr, want)
	}
	if _, err := tr.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("the archive holds more than the files given: %v", err)
	}
}

// checkEntry reads the archive's next entry: its path is relative to the container's root, and any
// user in the container may read it.
func checkEntry(t *testing.T, tr *tar.Reader, want rendered) {
	t.Helper()
	hdr, err := tr.Next()
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(tr)
	if err != nil {
		t.Fatal(err)
	}
	if "/"+hdr.Name != want.target || hdr.Mode != containerFileMode || !bytes.Equal(body, want.content) {
		t.Errorf("entry %q mode %o holds %q, want %q holding %q", hdr.Name, hdr.Mode, body, want.target, want.content)
	}
}

func TestRenderFilesErrors(t *testing.T) {
	v := testVars()
	v.WorkDir = t.TempDir()
	if out, _, err := renderFiles(nil, v, t.TempDir()); out != nil || err != nil {
		t.Errorf("no files = %v, %v", out, err)
	}
	files := []config.File{{Source: "missing.conf", Target: "/etc/x.conf"}}
	if _, _, err := renderFiles(files, v, t.TempDir()); err == nil {
		t.Error("a missing source file was accepted")
	}
	// a directory opens but cannot be read, so the failure surfaces rather than writing empty content
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "conf.d"), dirPerm); err != nil {
		t.Fatal(err)
	}
	unreadable := []config.File{{Source: "conf.d", Target: "/etc/y.conf"}}
	if _, _, err := renderFiles(unreadable, v, dir); err == nil {
		t.Error("a source that cannot be read was accepted")
	}
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != want {
		t.Errorf("%s holds %q, want %q", path, b, want)
	}
}

func TestStartProxyTarget(t *testing.T) {
	tg := &config.Target{Name: testName, Proxy: &config.Proxy{URL: "https://edge.test/${NAME}/"}}
	inst, err := Start(t.Context(), tg, testVars(), &fakeExec{})
	if err != nil {
		t.Fatal(err)
	}
	if inst.BaseURL != "https://edge.test/proxy-one" {
		t.Errorf("base URL = %q", inst.BaseURL)
	}
	if inst.Logs(t.Context()) != unset {
		t.Error("an unmanaged target has no logs")
	}
	if err := inst.Stop(t.Context()); err != nil {
		t.Errorf("stopping an unmanaged target: %v", err)
	}
}

func TestWaitReady(t *testing.T) {
	var calls int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls < readyAfter {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()
	probe := (&config.Target{Readiness: &config.Readiness{
		Timeout:  testdef.Duration(readyTimeout),
		Interval: testdef.Duration(time.Millisecond),
	}}).Probe()
	if err := WaitReady(t.Context(), ts.URL, probe, testVars()); err != nil {
		t.Fatalf("WaitReady: %v", err)
	}
	if calls < readyAfter {
		t.Errorf("probed %d times", calls)
	}
}

func TestWaitReadyFailures(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer ts.Close()
	probe := config.Readiness{
		Path:     "/",
		Status:   []int{http.StatusOK},
		Timeout:  testdef.Duration(shortTimeout),
		Interval: testdef.Duration(time.Millisecond),
	}
	err := WaitReady(t.Context(), ts.URL, probe, testVars())
	if err == nil || !strings.Contains(err.Error(), "not ready") {
		t.Errorf("WaitReady = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := WaitReady(ctx, ts.URL, probe, testVars()); err == nil {
		t.Error("WaitReady ignored a canceled context")
	}
	if err := WaitReady(t.Context(), "http://127.0.0.1:1", probe, testVars()); err == nil {
		t.Error("WaitReady succeeded against a closed port")
	}
}

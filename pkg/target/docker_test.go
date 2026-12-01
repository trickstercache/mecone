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
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trickstercache/mecone/pkg/config"
	"github.com/trickstercache/mecone/pkg/proto"
)

func dockerTarget(d *config.Docker) *config.Target {
	return &config.Target{Name: testName, Docker: d}
}

func TestNetworkMode(t *testing.T) {
	if got := NetworkMode(&config.Docker{Network: networkLab}); got != networkLab {
		t.Errorf("named network = %q", got)
	}
	want := NetworkBridge
	if runtime.GOOS == linuxGOOS {
		want = config.NetworkHost
	}
	if got := NetworkMode(&config.Docker{}); got != want {
		t.Errorf("default network = %q, want %q", got, want)
	}
}

func TestOriginHost(t *testing.T) {
	if got := OriginHost(&config.Target{}); got != config.LoopbackHost {
		t.Errorf("unmanaged origin host = %q", got)
	}
	if got := OriginHost(dockerTarget(&config.Docker{Network: networkLab})); got != hostname() {
		t.Errorf("networked origin host = %q", got)
	}
	want := DockerHostGateway
	if runtime.GOOS == linuxGOOS {
		want = config.LoopbackHost
	}
	if got := OriginHost(dockerTarget(&config.Docker{Network: config.NetworkHost})); got != want {
		t.Errorf("host network origin host = %q, want %q", got, want)
	}
	if got := OriginHost(dockerTarget(&config.Docker{Network: NetworkBridge})); got != DockerHostGateway {
		t.Errorf("bridge origin host = %q", got)
	}
}

func TestNetworkArgs(t *testing.T) {
	v := testVars()
	cases := map[string][]string{
		config.NetworkHost: {"--network", "host"},
		NetworkBridge:      {flagPublish, "127.0.0.1:18080:18080", "--add-host", DockerHostGateway + ":host-gateway"},
		networkLab:         {"--network", networkLab},
	}
	for network, want := range cases {
		if got := networkArgs(&config.Docker{Network: network}, v); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", network, got, want)
		}
	}
}

func TestDockerArgs(t *testing.T) {
	d := &config.Docker{
		Image:   imageNginx,
		Tag:     "1.27",
		Network: config.NetworkHost,
		Env:     []string{"ORIGIN=${ORIGIN_URL}"},
		Volumes: []string{"cache:/var/cache"},
		Command: []string{imageNginx},
		Args:    []string{"-p", "${LISTEN_PORT}"},
		Pull:    config.PullAlways,
	}
	got := dockerArgs(d, testVars(), "mecone-proxy-one-abcd1234")
	for _, want := range [][]string{
		{"create", "--rm", "--name", "mecone-proxy-one-abcd1234", "--hostname", testName, "--pull", config.PullAlways},
		{"--env", "ORIGIN=http://origin.test:9000"},
		{"--volume", "cache:/var/cache"},
		{"nginx:1.27", imageNginx, "-p", "18080"},
	} {
		if !containsRun(got, want) {
			t.Errorf("args %v lack %v", got, want)
		}
	}
}

func TestContainerHost(t *testing.T) {
	if got := containerHost("proxy_one.v2"); got != "proxy-one.v2" {
		t.Errorf("host name = %q", got)
	}
}

func containsRun(args, want []string) bool {
	for i := range args {
		if i+len(want) <= len(args) && slices.Equal(args[i:i+len(want)], want) {
			return true
		}
	}
	return false
}

func TestDockerURL(t *testing.T) {
	v := testVars()
	if got := schemeHTTP + dockerAddr(&config.Docker{Network: config.NetworkHost}, v, "c1", v.ListenPort); got != testBaseURL {
		t.Errorf("host URL = %q", got)
	}
	if got := dockerAddr(&config.Docker{Network: networkLab}, v, "c1", v.ListenPort); got != "c1:18080" {
		t.Errorf("network address = %q", got)
	}
}

func TestSeparateH2CListener(t *testing.T) {
	v := testVars()
	if got := published(v); !slices.Equal(got, []string{flagPublish, "127.0.0.1:18080:18080"}) {
		t.Errorf("one listener published as %v", got)
	}
	if len(v.alternates(v.addr)) != none {
		t.Error("a target with one listener has no alternate addresses")
	}
	v.H2CPort = testH2CPort
	if got := published(v); !containsRun(got, []string{flagPublish, "127.0.0.1:18081:18081"}) {
		t.Errorf("the h2c port is not published: %v", got)
	}
	if got := v.alternates(v.addr)[proto.H2C]; got != "http://127.0.0.1:18081" {
		t.Errorf("h2c address = %q", got)
	}
	if got := v.Expand("listen ${H2C_LISTEN_PORT};"); got != "listen 18081;" {
		t.Errorf("expanded = %q", got)
	}
}

func TestStartDocker(t *testing.T) {
	x := &fakeExec{out: []byte("container-id")}
	tg := dockerTarget(&config.Docker{
		Image:   imageNginx,
		Tag:     "1.27",
		Network: config.NetworkHost,
		Files:   []config.File{{Content: listenDirective, Target: "/etc/nginx/nginx.conf"}},
	})
	inst, err := Start(t.Context(), tg, testVars(), x)
	if err != nil {
		t.Fatal(err)
	}
	if inst.BaseURL != testBaseURL {
		t.Errorf("base URL = %q", inst.BaseURL)
	}
	name := startedContainer(t, x)
	checkCopiedAndStarted(t, x.seen(), name)
	if logs := inst.Logs(t.Context()); logs != "container-id" {
		t.Errorf("logs = %q", logs)
	}
	if err := inst.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	stop := x.seen()[len(x.seen())-fromEnd]
	if !slices.Equal(stop.Args, []string{"stop", "-t", stopTimeout, name}) {
		t.Errorf("stop command = %v", stop.Args)
	}
}

// checkCopiedAndStarted confirms the files went into the container as an archive before it started.
func checkCopiedAndStarted(t *testing.T, calls []Command, name string) {
	t.Helper()
	if len(calls) < startCalls {
		t.Fatalf("commands = %+v", calls)
	}
	cp, start := calls[second], calls[third]
	if !slices.Equal(cp.Args, []string{"cp", "-", name + ":/"}) || cp.Stdin == nil {
		t.Fatalf("copy command = %+v", cp)
	}
	tarball, err := io.ReadAll(cp.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	hdr, err := tar.NewReader(bytes.NewReader(tarball)).Next()
	if err != nil || hdr.Name != "etc/nginx/nginx.conf" {
		t.Errorf("archive entry = %+v, %v", hdr, err)
	}
	if !slices.Equal(start.Args, []string{"start", name}) {
		t.Errorf("start command = %v", start.Args)
	}
}

func TestStartDockerStepFailures(t *testing.T) {
	tg := dockerTarget(&config.Docker{
		Image: imageNginx,
		Files: []config.File{{Content: listenDirective, Target: "/etc/nginx/nginx.conf"}},
	})
	for _, step := range []string{"cp", "start"} {
		x := &fakeExec{out: []byte(noSuchImage), err: errors.New("exit status 1"), failOn: step}
		if _, err := Start(t.Context(), tg, testVars(), x); err == nil || !strings.Contains(err.Error(), noSuchImage) {
			t.Errorf("a failed %s gave %v", step, err)
		}
		// a container that never started is removed, since docker only removes one that exits
		last := x.seen()[len(x.seen())-fromEnd]
		if last.Args[first] != "rm" {
			t.Errorf("after a failed %s the last command was %v", step, last.Args)
		}
	}
	missing := dockerTarget(&config.Docker{Image: imageNginx, Files: []config.File{{Source: "missing.conf", Target: "/etc/x.conf"}}})
	if _, err := Start(t.Context(), missing, testVars(), &fakeExec{}); err == nil {
		t.Error("a missing source file reported a started container")
	}
}

func startedContainer(t *testing.T, x *fakeExec) string {
	t.Helper()
	run := x.seen()[first]
	if run.Path != dockerBin || run.Args[first] != "create" {
		t.Fatalf("first command = %+v", run)
	}
	name := run.Args[slices.Index(run.Args, "--name")+second]
	if !strings.HasPrefix(name, "mecone-"+testName+"-") {
		t.Errorf("container name = %q", name)
	}
	return name
}

func TestStartDockerFailure(t *testing.T) {
	x := &fakeExec{out: []byte(noSuchImage), err: errors.New("exit status 125")}
	tg := dockerTarget(&config.Docker{Image: imageNginx})
	_, err := Start(t.Context(), tg, testVars(), x)
	if err == nil || !strings.Contains(err.Error(), noSuchImage) {
		t.Errorf("Start = %v", err)
	}
}

func TestStopDockerFailure(t *testing.T) {
	x := &fakeExec{}
	inst, err := Start(t.Context(), dockerTarget(&config.Docker{Image: imageNginx}), testVars(), x)
	if err != nil {
		t.Fatal(err)
	}
	x.err = errors.New("exit status 1")
	if err := inst.Stop(t.Context()); err == nil {
		t.Error("a failed docker stop reported success")
	}
	if logs := inst.Logs(t.Context()); logs != unset {
		t.Errorf("logs after a failure = %q", logs)
	}
}

func TestInstanceDigest(t *testing.T) {
	tg := dockerTarget(&config.Docker{Image: imageNginx, Tag: imageTag, Network: config.NetworkHost})
	cases := map[string]string{
		"nginx@" + registryDigest + "\n": registryDigest,
		localImageID + "\n":              localImageID,
	}
	for out, want := range cases {
		x := &fakeExec{out: []byte(out)}
		inst, err := Start(t.Context(), tg, testVars(), x)
		if err != nil {
			t.Fatal(err)
		}
		if got := inst.Digest(t.Context()); got != want {
			t.Errorf("digest of %q = %q, want %q", out, got, want)
		}
		inspect := x.seen()[len(x.seen())-fromEnd]
		if !slices.Equal(inspect.Args, []string{"image", "inspect", "--format", digestFormat, imageNginx + colon + imageTag}) {
			t.Errorf("inspect command = %v", inspect.Args)
		}
	}
}

func TestInstanceDigestUnknown(t *testing.T) {
	if got := imageDigest(t.Context(), &fakeExec{err: errors.New(noSuchImage)}, imageNginx); got != unset {
		t.Errorf("digest of an image docker cannot inspect = %q", got)
	}
	// an endpoint Mecone does not manage runs no image it could name
	if got := new(Instance).Digest(t.Context()); got != unset {
		t.Errorf("digest of an unmanaged target = %q", got)
	}
}

func TestTLSListenerVars(t *testing.T) {
	v := testVars()
	v.TLSPort = testTLSPort
	got, err := v.withIdentity(containerTLSDir, []string{localhost}, time.Now())
	if err != nil || len(got.files) != issuedFiles || got.roots == nil {
		t.Fatalf("issued %d files, %v", len(got.files), err)
	}
	v = got.vars
	want := "18443 /etc/mecone-tls/cert.pem /etc/mecone-tls/key.pem /etc/mecone-tls/both.pem"
	if expanded := v.Expand("${TLS_LISTEN_PORT} ${TLS_CERT_FILE} ${TLS_KEY_FILE} ${TLS_PEM_FILE}"); expanded != want {
		t.Errorf("expanded = %q", expanded)
	}
	if addr := v.alternates(v.addr)[proto.H2]; addr != testTLSURL {
		t.Errorf("h2 address = %q", addr)
	}
	if args := published(v); !containsRun(args, []string{flagPublish, "127.0.0.1:18443:18443"}) {
		t.Errorf("the TLS port is not published: %v", args)
	}
}

func TestHTTP3SharesTheTLSPort(t *testing.T) {
	v := testVars()
	v.TLSPort, v.H3 = testTLSPort, true
	if got := v.alternates(v.addr)[proto.H3]; got != testTLSURL {
		t.Errorf("h3 address = %q", got)
	}
	if args := published(v); !containsRun(args, []string{flagPublish, "127.0.0.1:18443:18443/udp"}) {
		t.Errorf("the TLS port is not published over UDP: %v", args)
	}
	v.H3 = false
	if _, served := v.alternates(v.addr)[proto.H3]; served {
		t.Error("a target with no HTTP/3 listener has an h3 address")
	}
}

func TestNoTLSListenerIssuesNothing(t *testing.T) {
	plain, err := testVars().withIdentity(containerTLSDir, []string{localhost}, time.Now())
	if err != nil || plain.files != nil || plain.roots != nil || plain.vars.TLSCertFile != unset {
		t.Fatalf("a target with no TLS listener was issued %d files, %v", len(plain.files), err)
	}
}

func TestIssuedBundleHoldsBoth(t *testing.T) {
	v := testVars()
	v.TLSPort = testTLSPort
	got, err := v.withIdentity(containerTLSDir, []string{localhost}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	bundle := got.files[bundleFile].content
	if !bytes.Contains(bundle, got.files[keyFile].content) || !bytes.Contains(bundle, got.files[none].content) {
		t.Error("the combined file does not hold both the certificate and the key")
	}
}

func TestIssuedIdentity(t *testing.T) {
	names := []string{localhost, testHost, "proxy-one"}
	id, err := newIdentity(names, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// the files are a certificate and key a server can load, and the roots verify it by each name
	pair, err := tls.X509KeyPair(id.cert, id.key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[none])
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: id.roots, DNSName: name}); err != nil {
			t.Errorf("the certificate does not verify for %s: %v", name, err)
		}
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: id.roots, DNSName: "elsewhere.test"}); err == nil {
		t.Error("the certificate verified for a name it was not issued for")
	}
}

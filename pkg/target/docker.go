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
	"bytes"
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/trickstercache/mecone/pkg/config"
	"github.com/trickstercache/mecone/pkg/protocol"
)

const (
	udpSuffix = "/udp"
	// containerTLSDir is where a container finds the certificate issued for its TLS listener
	containerTLSDir = "/etc/mecone-tls"
	localhost       = "localhost"
	flagPublish     = "--publish"
	dockerBin       = "docker"
	// NetworkBridge publishes the proxy's port to this machine, which is how a container reaches a
	// Mecone running outside docker on hosts where a container cannot share the host's network.
	NetworkBridge = "bridge"
	// DockerHostGateway is the name a container uses for the machine running docker.
	DockerHostGateway = "host.docker.internal"

	stopTimeout  = "5"
	logTailLines = "40"
	nameIDLength = 8
	linuxGOOS    = "linux"
	colon        = ":"

	digestFormat = "{{if .RepoDigests}}{{index .RepoDigests 0}}{{else}}{{.Id}}{{end}}"
	digestSep    = "@"
	dash         = "-"
)

// NetworkMode is the network a target's container joins, resolving the default for this machine.
// Containers share the host's network only where that works; elsewhere the proxy's port is
// published instead, so one catalog runs on Linux, macOS and Windows alike.
func NetworkMode(d *config.Docker) string {
	switch {
	case d.Network != unset:
		return d.Network
	case runtime.GOOS == linuxGOOS:
		return config.NetworkHost
	default:
		return NetworkBridge
	}
}

// OriginHost is the host a target uses to reach its origin when the configuration names none.
func OriginHost(t *config.Target) string {
	if t.Docker == nil {
		return config.LoopbackHost
	}
	mode := NetworkMode(t.Docker)
	switch {
	case mode == config.NetworkHost && runtime.GOOS == linuxGOOS:
		return config.LoopbackHost
	case mode == config.NetworkHost, mode == NetworkBridge:
		return DockerHostGateway
	default:
		return hostname()
	}
}

func startDocker(ctx context.Context, t *config.Target, v Vars, x Exec) (*Instance, error) {
	dir, cleanup, err := workDir(t.Name)
	if err != nil {
		return nil, err
	}
	v.WorkDir = dir
	name := containerName(t.Name)
	// the certificate covers every name the proxy can be reached by, in or out of a docker network
	tlsFiles, err := v.withIdentity(containerTLSDir, []string{localhost, config.LoopbackHost, name, containerHost(t.Name)}, time.Now())
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("issuing a certificate for %s: %w", t.Name, err)
	}
	files, v, err := renderFiles(t.Docker.Files, tlsFiles.vars, t.BaseDir)
	if err != nil {
		cleanup()
		return nil, err
	}
	if err := runContainer(ctx, t.Docker, v, x, name, append(files, tlsFiles.files...)); err != nil {
		cleanup()
		return nil, err
	}
	addrOf := func(port int) string { return dockerAddr(t.Docker, v, name, port) }
	return &Instance{
		BaseURL:    schemeHTTP + addrOf(v.ListenPort),
		Alternates: v.alternates(addrOf),
		Roots:      tlsFiles.roots,
		logs:       func(ctx context.Context) string { return dockerLogs(ctx, x, name) },
		stop:       func(ctx context.Context) error { return stopContainer(ctx, x, name, cleanup) },
		digest:     func(ctx context.Context) string { return imageDigest(ctx, x, t.Docker.Ref()) },
	}, nil
}

// imageDigest names the image a reference resolved to on this machine: the registry digest when
// the image was pulled, otherwise its local ID.
func imageDigest(ctx context.Context, x Exec, ref string) string {
	out, err := x.Output(ctx, Command{Path: dockerBin, Args: []string{"image", "inspect", "--format", digestFormat, ref}})
	if err != nil {
		return unset
	}
	// a registry digest is written repository@digest; only the digest identifies the content
	_, digest, found := strings.Cut(string(bytes.TrimSpace(out)), digestSep)
	if !found {
		return string(bytes.TrimSpace(out))
	}
	return digest
}

// runContainer creates the container, copies its configuration files in, and only then starts it,
// so the proxy never runs without them.
func runContainer(ctx context.Context, d *config.Docker, v Vars, x Exec, name string, files []rendered) error {
	out, err := x.Output(ctx, Command{Path: dockerBin, Args: dockerArgs(d, v, name)})
	if err != nil {
		return fmt.Errorf("docker create %s: %w: %s", d.Ref(), err, bytes.TrimSpace(out))
	}
	if err := copyFiles(ctx, x, name, files); err != nil {
		discardContainer(ctx, x, name)
		return err
	}
	out, err = x.Output(ctx, Command{Path: dockerBin, Args: []string{"start", name}})
	if err != nil {
		discardContainer(ctx, x, name)
		return fmt.Errorf("docker start %s: %w: %s", d.Ref(), err, bytes.TrimSpace(out))
	}
	return nil
}

func copyFiles(ctx context.Context, x Exec, name string, files []rendered) error {
	if len(files) == none {
		return nil
	}
	tarball, err := archive(files, time.Now())
	if err != nil {
		return err
	}
	cmd := Command{Path: dockerBin, Args: []string{"cp", "-", name + colon + archiveRoot}, Stdin: bytes.NewReader(tarball)}
	if out, err := x.Output(ctx, cmd); err != nil {
		return fmt.Errorf("copying files into %s: %w: %s", name, err, bytes.TrimSpace(out))
	}
	return nil
}

// discardContainer removes a container that was created but never started, which docker's own
// removal on exit does not cover. It runs even when the start was canceled.
func discardContainer(ctx context.Context, x Exec, name string) {
	_, _ = x.Output(context.WithoutCancel(ctx), Command{Path: dockerBin, Args: []string{"rm", "--force", name}})
}

func stopContainer(ctx context.Context, x Exec, name string, cleanup func()) error {
	defer cleanup()
	out, err := x.Output(ctx, Command{Path: dockerBin, Args: []string{"stop", "-t", stopTimeout, name}})
	if err != nil {
		return fmt.Errorf("docker stop %s: %w: %s", name, err, bytes.TrimSpace(out))
	}
	return nil
}

func dockerArgs(d *config.Docker, v Vars, name string) []string {
	// the host name is the target's own, so a proxy that reports its host name says the same
	// thing on every run rather than a container ID that changes each time
	args := []string{"create", "--rm", "--name", name, "--hostname", containerHost(v.Name), "--pull", d.PullPolicy()}
	args = append(args, networkArgs(d, v)...)
	for _, e := range d.Env {
		args = append(args, "--env", v.Expand(e))
	}
	for _, vol := range d.Volumes {
		args = append(args, "--volume", v.Expand(vol))
	}
	args = append(args, d.Ref())
	args = append(args, v.ExpandAll(d.Command)...)
	return append(args, v.ExpandAll(d.Args)...)
}

// containerHost turns a target's name into a valid host name, in which an underscore is not allowed.
func containerHost(target string) string {
	return strings.ReplaceAll(target, "_", dash)
}

func networkArgs(d *config.Docker, v Vars) []string {
	switch mode := NetworkMode(d); mode {
	case config.NetworkHost:
		return []string{"--network", config.NetworkHost}
	case NetworkBridge:
		return append(published(v), "--add-host", DockerHostGateway+":host-gateway")
	default:
		return []string{"--network", mode}
	}
}

// published maps each port the proxy listens on to the same port on this machine, and the TLS
// port over UDP as well when the proxy serves HTTP/3 there.
func published(v Vars) []string {
	var args []string
	for _, port := range []int{v.ListenPort, v.H2CPort, v.TLSPort} {
		if port > none {
			p := strconv.Itoa(port)
			args = append(args, flagPublish, v.ListenHost+colon+p+colon+p)
		}
	}
	if v.H3 && v.TLSPort > none {
		p := strconv.Itoa(v.TLSPort)
		args = append(args, flagPublish, v.ListenHost+colon+p+colon+p+udpSuffix)
	}
	return args
}

// dockerAddr is where the client reaches one of the proxy's ports: a host or published port on
// this machine, or the container itself when Mecone shares a docker network with it.
func dockerAddr(d *config.Docker, v Vars, name string, port int) string {
	if mode := NetworkMode(d); mode == config.NetworkHost || mode == NetworkBridge {
		return v.addr(port)
	}
	return name + colon + strconv.Itoa(port)
}

func dockerLogs(ctx context.Context, x Exec, name string) string {
	out, err := x.Output(ctx, Command{Path: dockerBin, Args: []string{"logs", "--tail", logTailLines, name}})
	if err != nil {
		return unset
	}
	return string(bytes.TrimSpace(out))
}

func containerName(name string) string {
	return "mecone" + dash + name + dash + protocol.NewID()[:nameIDLength]
}

func hostname() string {
	name, err := os.Hostname()
	if err != nil {
		return config.LoopbackHost
	}
	return name
}

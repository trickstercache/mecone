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

package config

import (
	"net/http"
	"slices"
	"time"

	"github.com/trickstercache/mecone/pkg/proto"
	"github.com/trickstercache/mecone/pkg/protocol"
	"github.com/trickstercache/mecone/pkg/testdef"
)

// Kind is how a target runs.
type Kind string

const (
	// KindProxy is an endpoint Mecone does not manage, such as a proxy that is already running.
	KindProxy Kind = "proxy"
	// KindDocker is a container Mecone starts and stops around the target's tests.
	KindDocker Kind = "docker"
	// KindProcess is a local command Mecone starts and stops around the target's tests.
	KindProcess Kind = "process"
)

const (
	defaultReadyTimeout  = 30 * time.Second
	defaultReadyInterval = 250 * time.Millisecond
)

// Target is one proxy to test. Exactly one of Proxy, Docker or Process must be set, and which one
// decides how Mecone reaches, and whether it manages, the proxy.
type Target struct {
	Name string `yaml:"name"`
	// Label and Version are how reports present the target, such as "Nginx" and "1.30.8". Name
	// stays the same from run to run, so it must not carry a version; these may.
	Label     string     `yaml:"label,omitempty"`
	Version   string     `yaml:"version,omitempty"`
	Proxy     *Proxy     `yaml:"proxy,omitempty"`
	Docker    *Docker    `yaml:"docker,omitempty"`
	Process   *Process   `yaml:"process,omitempty"`
	Readiness *Readiness `yaml:"readiness,omitempty"`

	// Protocols are the client protocols this target can be tested over. Empty means whichever
	// the run asks for; a run that asks for others leaves them out for this target.
	Protocols []proto.Proto `yaml:"protocols,omitempty"`
	// H2CListener says a managed target serves h2c on a port of its own, ${H2C_LISTEN_PORT},
	// beside its main listener, which is left exactly as it was.
	H2CListener bool `yaml:"h2c_listener,omitempty"`
	// TLSListener gives a managed target a TLS port, ${TLS_LISTEN_PORT}, and a certificate issued
	// for the run, ${TLS_CERT_FILE} and ${TLS_KEY_FILE}; h2 is sent there.
	TLSListener bool `yaml:"tls_listener,omitempty"`
	// H3Listener says the target also serves HTTP/3, over UDP on the TLS port and with the same
	// certificate; h3 is sent there. It needs TLSListener.
	H3Listener bool `yaml:"h3_listener,omitempty"`

	// Settle is an optional pause after the target reports ready and before its tests start.
	Settle testdef.Duration `yaml:"settle,omitempty"`

	// BaseDir is the directory the target's relative paths resolve against, set when the file loads.
	BaseDir string `yaml:"-"`
}

// Proxy is a target Mecone only sends traffic to.
type Proxy struct {
	URL      string `yaml:"url"`
	Insecure bool   `yaml:"insecure,omitempty"`
	// OriginPort pins the port this target's origin binds, so a proxy Mecone does not configure can
	// be pointed at a known upstream address. Zero takes any free port, which only suits a proxy
	// that is told its upstream some other way.
	OriginPort int `yaml:"origin_port,omitempty"`
}

// Readiness is how Mecone decides a managed target is serving. The default fetches the origin's
// info endpoint through the proxy, which proves the whole client, proxy and origin path works.
type Readiness struct {
	Path     string           `yaml:"path,omitempty"`
	Status   []int            `yaml:"status,omitempty"`
	Timeout  testdef.Duration `yaml:"timeout,omitempty"`
	Interval testdef.Duration `yaml:"interval,omitempty"`
}

// Kind reports how the target runs.
func (t *Target) Kind() Kind {
	switch {
	case t.Docker != nil:
		return KindDocker
	case t.Process != nil:
		return KindProcess
	default:
		return KindProxy
	}
}

// TestedVersion is the version reports show for the target: the one the catalog states, or
// failing that the image tag a docker target runs.
func (t *Target) TestedVersion() string {
	if t.Version != unset || t.Docker == nil {
		return t.Version
	}
	return t.Docker.Tag
}

// TestedOver narrows the protocols a run asks for to the ones this target can be tested over,
// keeping the run's order.
func (t *Target) TestedOver(asked []proto.Proto) []proto.Proto {
	if len(t.Protocols) == none {
		return asked
	}
	var out []proto.Proto
	for _, p := range asked {
		if slices.Contains(t.Protocols, p) {
			out = append(out, p)
		}
	}
	return out
}

// Managed reports whether Mecone starts and stops the target.
func (t *Target) Managed() bool {
	return t.Kind() != KindProxy
}

// Probe returns the readiness settings with defaults applied.
func (t *Target) Probe() Readiness {
	r := Readiness{
		Path:     protocol.InfoPath,
		Status:   []int{http.StatusOK},
		Timeout:  testdef.Duration(defaultReadyTimeout),
		Interval: testdef.Duration(defaultReadyInterval),
	}
	if t.Readiness == nil {
		return r
	}
	if t.Readiness.Path != unset {
		r.Path = t.Readiness.Path
	}
	if len(t.Readiness.Status) > none {
		r.Status = t.Readiness.Status
	}
	if t.Readiness.Timeout > none {
		r.Timeout = t.Readiness.Timeout
	}
	if t.Readiness.Interval > none {
		r.Interval = t.Readiness.Interval
	}
	return r
}

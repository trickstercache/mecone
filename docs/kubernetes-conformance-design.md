# Kubernetes controller conformance: design

> **Status: proposed.** Nothing described here exists yet. It is a plan for a new test suite that
> measures Kubernetes Gateway API and Ingress controllers, starting with the Trickster 2.2
> gateway/ingress controller and the controllers it is most often compared with.

## Summary

Mecone today tests HTTP intermediaries against the RFCs. Trickster 2.2 adds a Kubernetes
Gateway API and Ingress controller, and we want to know how conformant it is and how it
compares with nginx, HAProxy, Traefik and Envoy as Kubernetes controllers.

The plan adds three suites, run by a separate `mecone-k8s` binary against controllers installed
in throwaway [kind](https://kind.sigs.k8s.io/) clusters:

| Suite | What it measures | Tests written by |
|---|---|---|
| `gateway-api` | Gateway API conformance: route attachment, matching, filters, status conditions | Upstream Kubernetes SIG Network suite, run as a dependency |
| `ingress` | `networking.k8s.io/v1` Ingress semantics: path types, precedence, hosts, TLS, classes | Mecone, from the Kubernetes API reference |
| `dataplane` | The existing Mecone HTTP suites, sent through each controller's data plane | Mecone (existing suites, unchanged) |

Results land in the same `results.Report` the rest of Mecone produces, so the existing Markdown,
JSON, YAML and CSV renderers, scoring and baseline diffs apply unchanged.

## Goals

- Measure Trickster's Gateway API and Ingress conformance before the 2.2 release, and keep
  measuring it in CI.
- Compare Trickster with other widely deployed controllers, installed the same way, at pinned
  versions, in the same environment.
- Produce the upstream `ConformanceReport` for Trickster so it can be submitted to the Gateway API
  project.
- Show how each controller's data plane handles HTTP semantics, which no existing Kubernetes
  conformance suite looks at.

## Non-goals

- Writing our own Gateway API conformance tests. The upstream suite is the definition of
  conformance; a parallel one would be both a large duplication and meaningless as a claim.
- Mesh conformance (`MESH-HTTP`, GAMMA). None of the controllers in scope is a mesh.
- Performance or scale testing. As with the HTTP suites, timings are recorded, never scored.
- Testing managed cloud load balancers. Everything runs in kind.

## Background

**Gateway API.** The Gateway API project publishes its conformance suite as a Go package,
`sigs.k8s.io/gateway-api/conformance`, licensed Apache 2.0. Tests are grouped into **profiles**
(`GATEWAY-HTTP`, `GATEWAY-TLS`, `GATEWAY-GRPC`, `MESH-HTTP`) and tagged with **features**. Each
feature has a support level: Core features are required by a profile, Extended features are
optional and only tested when an implementation claims them. The suite deploys its own backend
(an echo server that reports the request it received), applies Gateway and route manifests,
waits for status conditions, then sends traffic to the Gateway's address. Its output is a
`ConformanceReport` YAML that implementations submit upstream.

**Ingress.** There is no maintained Ingress conformance suite. The SIG Network
`ingress-controller-conformance` project is archived, and the Ingress API is frozen. Ingress
behavior is defined by the API reference and the `networking.k8s.io/v1` type documentation, which
is precise about path matching and precedence and much looser about everything else.

## Architecture

```mermaid
flowchart LR
  subgraph host
    K["mecone-k8s"]
  end
  subgraph kind["kind cluster (one per controller)"]
    direction LR
    CTL["controller under test<br/>(control plane)"]
    DP["controller data plane<br/>(LoadBalancer Service)"]
    O["mecone origins<br/>backend-a, backend-b, ..."]
    E["upstream echo backends"]
    CTL -. programs .-> DP
    DP --> O
    DP --> E
  end
  subgraph net["docker network: kind"]
    R["runner container<br/>conformance + mecone client"]
  end
  K -- "kind / helm / kubectl" --> kind
  K -- "starts, collects results" --> R
  R -- "test traffic" --> DP
  R -. "control plane (direct)" .-> O
  R -- "apply manifests, read status" --> kind
```

### A separate module and binary

The Gateway API suite pulls in `client-go`, `controller-runtime` and the Gateway API types: a
large dependency tree that the HTTP tester has no use for. The work therefore lives in its own
Go module inside this repository:

```text
k8s/
  go.mod                 # module github.com/trickstercache/mecone/k8s
  cmd/mecone-k8s/        # the host-side orchestrator
  runner/                # the code that runs inside the runner container
  pkg/cluster/           # kind cluster lifecycle
  pkg/install/           # controller installation (helm, manifests)
  pkg/k8sdef/            # Ingress test definition schema and validation
  pkg/ingress/           # Ingress suite execution and judging
  pkg/gatewayapi/        # upstream suite wrapper and result mapping
  suites/ingress/        # Ingress tests, YAML, embedded
  Dockerfile             # runner image (also used as the in-cluster origin image)
```

The `k8s` module imports the main module (`pkg/results`, `pkg/report`, `pkg/client`,
`pkg/origin`, `pkg/corpus`, `suites`). The main module never imports `k8s`, so `mecone` keeps
its current dependency list and binary size. A `go.work` file at the repository root lets both
modules build together during development. `make lint` and `make test` grow to cover the second
module under the same `.golangci.yml`, with no exclusions.

### One kind cluster per controller

GatewayClasses, CRDs, admission webhooks and IngressClasses are cluster-scoped, and controllers
frequently install their own copy of the Gateway API CRDs at a version of their choosing. Two
controllers in one cluster would interfere, and a failure would be hard to attribute. Each
controller therefore gets a fresh cluster, which is deleted when its run finishes.

Clusters are expensive (roughly 1-2 GB of memory each, plus the controller), so controllers run
one at a time by default. `target_concurrency` from the existing catalog format bounds it when
the host has room for more.

`mecone-k8s` drives the `kind`, `helm` and `kubectl` CLIs, the same way `pkg/target` drives the
`docker` CLI, rather than linking their Go libraries. This keeps the dependency tree and lint
surface down, and the exact commands are easy to reproduce by hand when an install misbehaves.

### Reaching the data plane

The upstream suite sends traffic to whatever address a Gateway publishes in its status. In kind,
a LoadBalancer Service gets an address only with a load-balancer provider, and on macOS the kind
node network is not reachable from the host at all, because Docker runs in a VM.

So the tests do not run on the host. They run in a **runner container** attached to the `kind`
docker network, where node and load-balancer addresses are routable on both Linux and macOS:

- `cloud-provider-kind` assigns LoadBalancer addresses on the `kind` network, so Gateways and
  ingress controller Services get real, reachable addresses in their status.
- The runner image holds the compiled upstream conformance test binary, the Ingress suite runner
  and the Mecone client. It gets a kubeconfig that points at the cluster's internal API address.
- `mecone-k8s` on the host starts the runner, streams its output, and copies results out of it
  when it exits.

### Mecone origins in the cluster

The `ingress` and `dataplane` suites use Mecone's own origin as the backend. The runner image
doubles as the origin image (`mecone origin`), loaded into the cluster with `kind load
docker-image`, so nothing is pulled from a registry.

Each origin runs as its own Deployment with two Services:

- a **backend Service** (ClusterIP), which Ingresses and routes point at;
- a **control Service** (LoadBalancer), which the runner uses to upload scripts and read
  request logs directly, so control traffic never depends on the controller under test.

The Ingress suite deploys several origins (`backend-a`, `backend-b`, `backend-c`). To learn which
backend a request was routed to, the runner reads each origin's log for the test's ID; the
origin that logged the request is the one that received it. No change to the wire protocol is
needed.

## The `gateway-api` suite

### Running the upstream suite

The upstream suite is built on `testing.T`: it runs each conformance test as a Go subtest. The
`k8s/runner` package therefore contains a small `_test.go` file that configures
`suite.NewConformanceTestSuite` from flags and calls its `Run`. The runner image contains the
compiled test binary (`go test -c`), and the runner executes it with `-test.v=test2json`.

Per-test outcomes come from the `test2json` event stream. Profile and feature membership, and the
upstream report itself, come from the `ConformanceReport` the suite writes at the end. The
pinned version of `sigs.k8s.io/gateway-api` in `k8s/go.mod` determines both the tests and the CRD
version installed into every cluster, so every controller is measured against the same release.

### Claimed and full runs

Upstream conformance is measured against the features an implementation claims. That is the
right bar for a conformance claim, but it hides compatibility gaps: a controller that claims
nothing Extended scores perfectly on Extended.

Each controller is therefore run twice:

| Run | Features tested | Answers |
|---|---|---|
| `claimed` | Core features of each profile, plus the Extended features listed in the catalog for that controller | Is the controller conformant to what it says it supports? |
| `full` | Every feature the pinned suite knows | How much of the Gateway API does it actually implement? |

Only the `claimed` run produces the `ConformanceReport` worth submitting upstream. The `full` run
is the comparison that matters for compatibility work.

### Mapping to Mecone results

| Upstream | Mecone `results.Result` |
|---|---|
| Profile (`GATEWAY-HTTP`) | `Suite`: `gateway-api`; the profile is recorded as the result's `Group` prefix |
| Feature (`HTTPRouteQueryParamMatching`) | `Group`: `<profile>/<feature>` |
| Test short name (`HTTPRouteQueryParamMatching`) | `ID`: kebab-cased, prefixed `gw-` |
| Core feature | `Level`: `must` |
| Extended feature | `Level`: `should` |
| Implementation-specific behavior | `Level`: `info` |
| Subtest passed / failed / skipped | `Outcome`: `pass` / `fail` / `skipped` |
| Setup failed (manifests never accepted, Gateway never got an address) | `Outcome`: `inconclusive` |
| Suite crashed or timed out | `Outcome`: `error` |

`ClientProto` is `h1` for HTTP tests, and `h2` for gRPC and TLS tests that use it. Upstream test
failure messages are copied into `Messages`.

`testdef.Ref` only accepts RFC citations today. It grows a second form, `GEP<number>`, linking
to the Gateway Enhancement Proposal that defines the behavior, and a third for the Kubernetes API
reference (see [the Ingress suite](#the-ingress-suite)). `Ref.URL` and `Ref.Valid` change
accordingly; this is the only change the main module needs for this suite.

### Retries

Reconciliation timing makes some upstream tests flaky in kind. A failed test is rerun once by
default (`retries` in the catalog). A test that passes on retry is recorded as `pass` with a
message saying it needed a retry, so a controller that is often slow to converge is visible in
the report without being scored as non-conformant.

## The `ingress` suite

### Scope

Tests are written from the Kubernetes API reference for `networking.k8s.io/v1`, not ported from
any other project.

| Group | Example tests | Typical level |
|---|---|---|
| `path-exact` | `Exact` matches only the exact path, case-sensitively; no trailing-slash equivalence | `must` |
| `path-prefix` | `Prefix` matches element by element: `/foo` matches `/foo/bar` and `/foo/`, not `/foobar` | `must` |
| `precedence` | Longest matching path wins; on equal length `Exact` beats `Prefix` | `must` |
| `hosts` | Exact host match; `*.example.test` matches one label only; host-less rules match any host | `must` |
| `default-backend` | `spec.defaultBackend` serves requests that match no rule | `must` |
| `tls` | TLS terminates with the referenced Secret; the right certificate is chosen by SNI | `must` |
| `classes` | `spec.ingressClassName` selects the controller; the default-class annotation is honored; other classes are ignored | `must` / `should` |
| `status` | `status.loadBalancer.ingress` is populated with a reachable address | `should` |
| `updates` | Changing or deleting a rule takes effect without restarting anything | `should` |
| `merging` | Rules for one host split across several Ingresses are combined | `info` |
| `implementation-specific` | `ImplementationSpecific` path behavior is recorded, never scored | `info` |

The full list is expected to be 30 to 50 tests. Behavior the API leaves undefined is `info`, so
a controller is never scored on a choice the spec allowed it to make.

### Test definitions

The Ingress suite needs Kubernetes resources and backend identity, which the HTTP `testdef`
schema has no place for, so it gets its own schema in `k8s/pkg/k8sdef`. It follows the same
conventions: strict YAML, suite and group files, kebab-case IDs prefixed with the group, a
required `level` and `refs`, validation of every test before anything runs.

```yaml
- id: path-prefix-element-boundary
  title: A Prefix path matches whole path elements, so /foo does not match /foobar.
  level: must
  refs: [K8S-ingress#path-types]
  resources:
    - kind: Ingress
      rules:
        - host: ${host}
          paths:
            - { path: /foo, type: Prefix, backend: a }
      default_backend: b
  steps:
    - { path: /foo/bar, backend: a }
    - { path: /foo,     backend: a }
    - { path: /foobar,  backend: b }
```

`resources` is a compact form that `k8sdef` expands into real Ingress manifests; a raw
`manifest:` escape hatch covers anything the compact form can't express. `${host}` expands to a
host unique to the test (`<id>.ingress.mecone.test`), so tests isolate by host and run
concurrently without colliding, even when they need to own `/`. Each step names the backend
that must receive the request, or a `status` the client must get when no backend should.

### Waiting for the controller

Applying an Ingress says nothing about when the data plane is ready. Before running its steps,
each test adds one extra rule routing a readiness path to `backend-a` and polls it through the
data plane until it arrives, up to a per-controller `programmed_timeout`. A test whose readiness
probe never arrives is `inconclusive`: the controller never applied it, which is reported but not
counted as a wrong answer about path matching.

## The `dataplane` suite

For each controller, the runner deploys one origin and a Gateway with a catch-all HTTPRoute (or,
in ingress mode, a catch-all Ingress) pointing at it, then runs the built-in HTTP suites with
the existing `pkg/client` runner. The client sends test traffic to the Gateway's address and
reaches the origin's control plane through its control Service (`OriginControl`).

This is the same measurement as `make industry-test`, but of each proxy as deployed by its
Kubernetes controller rather than as configured by hand, with whatever caching and forwarding
behavior the controller's defaults produce.

## Catalog

The catalog is a separate YAML file with its own strict schema, in the style of
`catalogs/industry-wide/mecone.yaml`:

```yaml
cluster:
  node_image: kindest/node:v1.34.0        # pinned per catalog
  gateway_api_channel: standard           # or experimental

run:
  suites: [gateway-api, ingress, dataplane]
  target_concurrency: 1
  retries: 1

controllers:
  - name: trickster
    install:
      helm:
        chart: oci://ghcr.io/trickstercache/charts/trickster
        version: 2.2.0
        values: conf/trickster-values.yaml
    gateway:
      class: trickster
      profiles: [GATEWAY-HTTP]
      features: [HTTPRouteQueryParamMatching, HTTPRouteMethodMatching]
    ingress:
      class: trickster
    timeouts:
      programmed: 60s

  - name: envoy-gateway
    install:
      helm:
        chart: oci://docker.io/envoyproxy/gateway-helm
        version: v1.x.y
    gateway:
      class: eg
      profiles: [GATEWAY-HTTP, GATEWAY-TLS, GATEWAY-GRPC]
```

Chart names and versions above are placeholders; real values are pinned when the catalog is
written. A controller with no `gateway:` section skips the `gateway-api` suite, and one with no
`ingress:` section skips the `ingress` suite. The skip shows in the report rather than vanishing.

## Controllers in scope

| Name | Gateway API | Ingress | Notes |
|---|---|---|---|
| Trickster | Trickster 2.2 controller | Trickster 2.2 controller | The reason for this suite |
| Envoy | Envoy Gateway | — | Envoy Gateway does not implement Ingress |
| Traefik | Traefik (Kubernetes Gateway provider) | Traefik (Kubernetes Ingress provider) | One install covers both |
| NGINX | NGINX Gateway Fabric | F5 NGINX Ingress Controller | The community `ingress-nginx` was retired in 2026 and is not included |
| HAProxy | To be confirmed | HAProxy Kubernetes Ingress Controller | HAProxy's Gateway API support depends on which product is used; pick one before writing the catalog |

Each controller is installed with its documented defaults, plus only what is needed to listen,
to watch its class and, for proxies with a cache, to turn on the cache it ships with. As with the
industry-wide catalog, the goal is an honest measurement of each controller as configured, not a
ranking produced by tuning.

### Trickster and caching

The upstream suite assumes every request reaches its echo backend. A cache that stores the echo
backend's responses would make header-matching and request-mirroring tests fail for reasons that
have nothing to do with routing.

Trickster runs the `gateway-api` suite in its default configuration. Any failure traced to
caching is a real finding — users will hit it too — and is fixed in Trickster rather than
configured away. A second catalog entry, `trickster-nocache`, runs with caching turned off so a
caching-related failure can be confirmed by comparison. Any Trickster-specific annotations or
labels the catalog sets use the `trickstercache.org` domain.

## Reporting

- One `results.Run` per (controller, suite, mode), named like `trickster / gateway-api (claimed)`,
  in catalog order. The existing Markdown, JSON, YAML and CSV writers render them as they are.
- Scoring is unchanged: per-level pass rates over conclusive results, combined with the existing
  weights. A Gateway API Core failure therefore weighs exactly as an RFC MUST failure does.
- Each controller's upstream `ConformanceReport` YAML is copied next to the report
  (`reports/<date>/conformance-<controller>.yaml`), unmodified.
- `make k8s-test` writes reports under `catalogs/k8s-controllers/reports/`, matching
  `industry-test`. A quarterly "State of Kubernetes Gateways" section can be added to the SOTI
  report once the numbers are stable.

## Runtime and CI

A full run is far slower than the HTTP catalog: about a minute to create a cluster, one to three
minutes to install and settle a controller, and 10 to 30 minutes for the two Gateway API runs,
depending on the profiles. With five controllers run one at a time, expect roughly one to two
hours.

- `make k8s-test` is a separate target and is never part of `make industry-test`.
- CI runs Trickster alone on pull requests that touch the controller, and the full catalog on a
  schedule.
- Required on the host: Docker, `kind`, `helm`, `kubectl` and `cloud-provider-kind`. `mecone-k8s
  doctor` checks for them and their versions before creating anything.

## Testing the tester

The 93% coverage target applies to the new module. Everything except the cluster itself is unit
tested: catalog and definition validation, manifest expansion, `test2json` parsing, result
mapping, readiness polling, and Ingress judging against fake origin logs. Cluster lifecycle and
the end-to-end runs are exercised by a separate, opt-in integration target, since they need
Docker and take minutes.

## Licensing

The upstream Gateway API conformance suite is Apache 2.0 and is used as an unmodified Go
dependency, not copied into this repository. The Ingress suite is written directly from the
Kubernetes API reference, under the same independence rule as the HTTP suites: no test
definitions, schemas or protocols are ported from other test projects.

## Plan

| Phase | Work | Estimate |
|---|---|---|
| 1 | `k8s` module, kind lifecycle, runner image, `cloud-provider-kind`, Trickster and Envoy Gateway installs, upstream suite `claimed` run, result mapping | 2–3 weeks |
| 2 | `full` runs, retries, remaining Gateway API controllers, `make k8s-test`, report artifacts | 1 week |
| 3 | `k8sdef` schema, in-cluster origins, Ingress runner and judging, first 30+ Ingress tests | 2–3 weeks |
| 4 | `dataplane` suite through Gateway and Ingress | 1 week |
| 5 | CI jobs, first published comparison | under 1 week |

Phase 1 alone answers the most urgent question — how close Trickster 2.2 is to Gateway API
conformance — and proves the harness on a second controller.

## Open questions

1. Which HAProxy product is the Gateway API comparison point?
2. Should the `full` Gateway API run use the experimental channel CRDs, or stay on standard so
   every controller sees the same API?
3. Is Ingress scored per controller in ingress mode only, or should controllers that implement
   both APIs also be compared on the same routing behavior expressed both ways?
4. Does the runner image get published, so contributors can skip building it, or is it always
   built locally from the checkout under test?

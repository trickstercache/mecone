# Mecone architecture

Mecone tests an HTTP intermediary (a reverse proxy, a cache, a CDN edge) by standing on both
sides of it. The **client** sends requests into the proxy under test. The **origin** sits behind
the proxy and answers whatever the proxy forwards. Because Mecone controls both ends, each test
can assert on the two legs of the exchange: what the proxy returned to the client, and what it
sent to the origin.

One binary plays either role, or both at once. Given a catalog of targets, it also starts the
proxies themselves, gives each its own origin, and tests them in a single run.

```mermaid
flowchart LR
  subgraph client side
    C["mecone client"]
  end
  subgraph under test
    P["proxy / cache"]
  end
  subgraph origin side
    O["mecone origin"]
  end
  C -- "/t/{id}/... test traffic" --> P
  P -- "forwarded test traffic" --> O
  C -. "/_mecone/v2/... control plane<br/>(direct, or through the proxy)" .-> O
```

## Test lifecycle

```mermaid
sequenceDiagram
  participant C as client
  participant P as proxy under test
  participant O as origin
  C->>O: PUT /_mecone/v2/scripts/{id} (responses + step map)
  loop each step
    C->>P: GET /t/{id}/... with Mecone-Step: n
    alt the proxy forwards
      P->>O: GET /t/{id}/...
      O-->>O: record request, pick response for step n
      O->>P: scripted response
    end
    P->>C: response
  end
  C->>O: GET /_mecone/v2/logs/{id}
  O->>C: what the origin received
  C-->>C: judge every step, produce an outcome
  C->>O: DELETE /_mecone/v2/scripts/{id}
```

1. The client creates a random 128-bit **test ID** for each (test, client protocol) pair. All
   of that test's traffic lives under `/t/{id}/`, so its cache keys can't collide with any
   other test's, even when tests run concurrently or are rerun against a warm cache.
2. It uploads the test's **script**: a set of named responses, and which response answers
   each step.
3. It sends each request step through the proxy with a `Mecone-Step` header. Wait steps pause
   the sequence, for example to let a stored response go stale.
4. The origin answers each request that reaches it and appends an entry to the test's
   **request log**. The entry is written before any response bytes are sent, so the log is
   complete by the time the client has a response.
5. The client fetches the log and hands its observations and the log to the **checker**, which
   decides the outcome.

## Control plane

The control plane is versioned JSON over HTTP under `/_mecone/v2/`. Every control response
carries `Cache-Control: no-store`, so it can safely go through the proxy under test when the
client can't reach the origin directly (`client -control` omitted).

| Method and path | Body | Result |
|---|---|---|
| `GET /_mecone/v2/info` | | `Info`: tool name, version, protocol version, listeners |
| `PUT /_mecone/v2/scripts/{id}` | `Script` | `204`; replaces any existing script and log for the ID |
| `DELETE /_mecone/v2/scripts/{id}` | | `204`; removes the script and its log |
| `GET /_mecone/v2/logs/{id}` | | `Log`: the requests the origin received for the ID |

The client refuses an origin whose `Info.Protocol` differs from its own. Any incompatible
change to the documents in `pkg/protocol` must bump `protocol.Version` and the `v2` path
segment. Scripts decode strictly (unknown fields are rejected), so version skew fails loudly.
Abandoned scripts expire after 30 minutes, and each test's log is capped at 1000 entries.

## Wire headers

| Header | Direction | Meaning |
|---|---|---|
| `Mecone-Step` | client → origin | 1-based position of the step in the test. The origin picks its response with it. |
| `Mecone-Response` | origin → client | Name of the scripted response the origin served |
| `Mecone-Origin-Seq` | origin → client | Arrival order of this request among the test's requests |
| `Mecone-Origin-Time` | origin → client | Origin clock when the response was built (Unix ms) |

A request that arrives without a recognized step number is answered with the response of the
test's last request step. This covers requests a proxy makes on its own, such as background
revalidation.

## The origin

The origin (`pkg/origin`) behaves like a well-behaved HTTP server unless a test says otherwise:

- **Conditional requests.** For a `200` response, `If-None-Match` is compared with the
  response's `ETag` using weak comparison, falling back to `If-Modified-Since` against
  `Last-Modified`. A match returns `304`. Set `ignore_conditionals` to always send the full
  response.
- **Ranges.** With `ranges: true`, the response is served through `http.ServeContent`, which
  handles single and multipart ranges, `If-Range`, and `416`. A `Range` field the server must
  ignore — one on a method other than `GET`, or in a range unit other than `bytes` — is dropped
  first, so those requests get the whole representation.
- **Extras.** 1xx interim responses, trailers, a pause before the response (`delay`), and
  aborting the connection (`disconnect`).
- **Framing.** A response can go out in pieces with pauses between them (`chunk_size`,
  `chunk_delay`), compressed (`encoding: gzip`), without a `Date` field (`omit_date`), or cut
  short after part of its body (`truncate_after`).
- **Raw responses.** With `raw`, the origin takes the connection away from its HTTP server and
  writes the test's bytes to it unchanged, then closes it. This is the only way to send what a
  correct server never would: a malformed message, or one framed the way HTTP/1.0 framed them.
- **Templates.** Header values may use `${now}`, `${now+1h}` or `${now-90s}`, which render as
  IMF-fixdate when the response is built, or as an obsolete date format when asked
  (`${now|rfc850}`); `${repeat:N:text}` for long values; and `${test_path}` for the test's URL.
- **Request content.** The origin reads the content of every request before answering and
  records its length, a digest, its first 4 KiB, and any trailers, along with the HTTP version
  the request arrived in and the fields as the proxy sent them.
- **Defaults.** A missing status means `200`, and a missing `Content-Type` means
  `text/plain; charset=utf-8`.

Listeners: cleartext serves HTTP/1.1 and h2c; TLS serves HTTP/1.1 and HTTP/2; a QUIC listener,
when one is asked for, serves HTTP/3 with the same certificate. The protocol each
request arrived on is logged, so results record which protocol the proxy used upstream.

## The client

The client (`pkg/client`) builds one transport per client protocol (`pkg/proto`): Go's own for
HTTP/1.1 and HTTP/2, and `quic-go`'s for HTTP/3. Transports
never follow redirects, never negotiate compression, and ignore proxy environment variables,
so every response the checker sees is exactly what the proxy sent. The client captures 1xx
responses (via `httptrace`), trailers, the negotiated protocol and transport errors. A proxy
that resets a connection fails the test rather than crashing the harness.

**Raw steps.** A step may give its request as bytes. Those go to `pkg/rawhttp`, a client that
writes exactly what it is given to a connection of its own and reads the replies with a parser
that repairs nothing: it records a bare line feed, a folded field line, whitespace before a
colon, both kinds of framing at once, a malformed chunk, and anything that arrives after the last
reply. This is the only way to send a request no client library will produce, and the only way to
see what a library would have hidden in the answer.

**Frame steps.** For HTTP/2 a step may describe frames instead, which go to `pkg/rawh2`: it
writes each as described, using only the framer and header compression of `golang.org/x/net`,
and reports what the proxy did with the stream and the connection. For HTTP/3, `pkg/rawh3` does
the same for the frames the two protocols share, over QUIC streams from `quic-go`.

**One set of connections per test.** Each job gets a client of its own and closes its connections
when it ends. A request the proxy never answers, or a connection it leaves unusable, can then
only affect the test that used it, not whichever test happened to pick that connection up next.

**Disruptive tests run last, alone.** A test whose origin drops a connection, cuts a response
short or sends a raw response can make a proxy answer other requests with errors for a while. Those tests, and any that require them, wait until
every ordinary job has finished and then run one at a time.

**Scheduling.** Every (test, protocol) pair is a job. Jobs run concurrently, bounded by
`-concurrency`. A job with `requires` first waits for the jobs it depends on and only then takes
a concurrency slot, so dependency chains can't deadlock the pool. If a dependency did not pass
on the same protocol, the dependent job is *skipped*: its precondition, such as "this proxy
reuses fresh responses", doesn't hold.

## Judging

`pkg/check` turns observations and the origin log into failures, and failures into one
outcome:

| Outcome | When |
|---|---|
| `pass` | Every expectation held |
| `fail` | An expectation on a non-arrange step did not hold, or a request failed at the transport level |
| `inconclusive` | An expectation on an `arrange` step did not hold, so the scenario never got set up |
| `skipped` | The test doesn't apply over this protocol, or a required test did not pass |
| `error` | The harness failed (control plane unreachable, canceled run); nothing was learned about the proxy |

## Scoring

`pkg/report` computes per-level pass rates over conclusive results only (`pass` and `fail`), then
combines them into a single weighted score:

- `must` counts ten times, `should` four times, and `may` once — the baseline.
- The score is `100 × weighted passes ÷ weighted totals`, truncated to a whole number, so the
  three levels become one figure without any of them being judged in isolation.
- Each suite is scored the same way as the run as a whole, so a weak area stays visible.
- `info` is listed but never scored, and inconclusive, skipped and errored results are reported
  separately rather than counted against the score.
- Nothing conclusive means no score, which reports distinguish from a score of zero.

Reports come in Markdown, JSON, or the plain text score table that `run` and `client` print to
stdout, and can list outcome changes against a baseline run.

## Comparing reports

A report compared with a baseline answers two questions: how did each score move, and why could
it have moved. The first is the table of score changes, a row per target and per suite. The
second is three lines above it, saying whether the tests, the client protocols and the product
versions differ between the two runs. A comparison is only easy to read when one of those
differs, which is why the published reports change one at a time: new product versions on the
previous tests, then new tests on the same product versions.

Three things recorded in every results file make those lines possible:

- **Target identity.** Each run carries the catalog's `label` and `version` for its target, and
  for a container the image, the tag, and the digest docker resolved the tag to. Two runs of an
  unchanged tag whose digests differ are reported as such.
- **A fingerprint of the tests.** Each result carries a short digest of its test's definition,
  and the report one digest over all of them. The digest is taken from what a definition means,
  with empty fields left out, so reformatting a suite file or adding an optional field to the
  schema moves nothing, and changing an expectation does. A comparison can therefore count the
  tests added, removed and changed without anyone keeping that list.
- **The build.** The Go toolchain that compiled the binary and the Go version its module
  declares, since both ends of every exchange are Go's HTTP implementation.

Baseline runs are matched to targets by catalog name, so names stay the same from one report to
the next and never carry a version. Scores on both sides are computed when the comparison is
rendered, never read from a file.

A published report's title, introduction and notes come from a report file (see
[configuration.md](configuration.md#report-files)) and are stored in the results, so the
rendered page can always be reproduced from the data.

## Testing a catalog of targets

A configuration file (`-config`, see [configuration.md](configuration.md)) can name a catalog of
proxies. `run` and `client` then test every one of them, and `pkg/orchestrate` keeps the runs
apart.

```mermaid
flowchart LR
  R["mecone run -config catalog.yaml"]
  R -->|"up to target_concurrency at once"| N
  R --> T
  subgraph N["target: nginx"]
    direction LR
    NC["client"] --> NP["nginx container"] --> NO["origin, own port"]
  end
  subgraph T["target: trickster"]
    direction LR
    TC["client"] --> TP["trickster container"] --> TO["origin, own port"]
  end
```

**One origin per target.** Each target gets its own origin, listening on its own ephemeral port
for the length of that target's tests. Scripts, request logs and cache state therefore never
cross between targets, and two targets can run the same test, with the same test IDs, at the
same time. The client reaches that origin's control plane directly on loopback, never through
the proxy under test.

**Bounded concurrency.** Targets run concurrently, no more than `target_concurrency` at a time
(default 10). Within a target, tests run at `-concurrency` as usual. Setting
`target_concurrency: 1` trades wall time for quieter timings.

**Catalog order, whatever the schedule.** Each target writes its run into its own slot in a slice
indexed by catalog position, so a target that starts late and finishes first still appears where
the catalog put it. Every renderer — the terminal summary, Markdown, JSON, YAML and CSV — walks that
slice in order, so all five agree.

**Readiness before tests.** `pkg/target` starts the container or process, then polls the target
until it answers — by default fetching `/_mecone/v2/info` *through the proxy*, which proves the
whole client-proxy-origin path works before a single test runs. A test failure therefore means
something about the proxy's behavior, not that the run started too early.

**A failed target is a result, not an abort.** A target that cannot be started, never becomes
ready, or fails part way through is recorded as a run with an `error` and the reason, while the
other targets carry on. Recent output from the container or process is attached to the error.
The report covers every target in catalog order; the command exits non-zero afterwards, so a
lifecycle failure is never mistaken for a pass. `report -min-must` holds each target to the bar
separately, and a target that was never tested fails it.

A report with more than one run leads with a table of targets and then a section per target.
Baseline runs are matched to targets by name, so a catalog run can be compared to an earlier
catalog run.

Lifecycle work lives in `pkg/target`: container and process startup, `${...}` interpolation,
rendering configuration files, readiness polling, and shutdown (a stop command, or `SIGTERM`
then `SIGKILL` to the process group). Shutdown runs on a detached context with a grace period,
so canceling a run still stops what it started.

## Timings and raw request rows

Every request step records what it cost the client: time to first byte, total time through
reading the body, whether the connection was reused, and the bytes read. The client collects
these with `httptrace` as it sends the request it was going to send anyway.

These numbers are **reported**, and nothing reads them to judge or score: no pass rate or score
depends on how fast a proxy is, and a slow machine does not lower a score. The one exception is
a test that sets an `elapsed` bound on a step, which is how a requirement that is itself about
time gets tested, such as answering from a stale response without waiting for the origin. Such a
bound is written far from what either behavior produces, so it separates the two behaviors and
not two machines. Apart from that, the timings are there to explain a result — a `total_ms`
that matches a test's `delay` says the response came from the origin — and to watch for drift
between runs. The CSV writer is the only other thing that reads them back.

## Package map

| Package | Role | Depends on |
|---|---|---|
| `pkg/protocol` | Wire contract: paths, headers, `Script`, `Log`, date templates | stdlib |
| `pkg/proto` | Protocol names, scheme rules, client transports | stdlib |
| `pkg/testdef` | Definition schema, validation, conversion to a `Script` | protocol, proto |
| `pkg/corpus` | Strict YAML loading, cross-test validation, selection, test fingerprints | testdef |
| `pkg/origin` | Origin role | protocol, proto |
| `pkg/check` | Expectations → failures → outcome | testdef, protocol, results |
| `pkg/client` | Client role | check, protocol, proto, testdef, results |
| `pkg/results` | Run record, JSON and YAML I/O | stdlib |
| `pkg/report` | Weighted scores, reports, baseline diffs, score changes, notes, CSV rows | results, testdef |
| `pkg/config` | Configuration file: run defaults, origin settings, target catalog; report files | proto, protocol, results, testdef |
| `pkg/target` | Starting and stopping proxies, interpolation, readiness | config, protocol |
| `pkg/orchestrate` | A run per target: own origin, concurrency, error attribution | client, config, origin, results, target |
| `pkg/cli` | Commands and flags | everything above |
| `suites` | Built-in YAML suites, embedded | stdlib |

The origin never imports the definition schema. It only understands the `pkg/protocol`
documents, so the test format can change without touching deployed origins.

## Extending Mecone

- **New tests** need only YAML; see [writing-tests.md](writing-tests.md).
- **New expectation kinds** (for example, checking multipart bodies) go in `testdef.Expect`, with
  validation in `testdef` and evaluation in `pkg/check`.
- **New origin behaviors** go in `protocol.Response` (a wire change: bump the protocol version
  if it's incompatible), `testdef.Response`, the conversion in `testdef/script.go`, and
  `origin/respond.go`.
- **HTTP/3** needs a QUIC transport in `pkg/proto` and a QUIC listener in `pkg/origin`.
  `proto.H3` is already reserved and returns `proto.ErrUnsupported`.

## Independence

Mecone is licensed under Apache 2.0. Its schema, wire protocol and tests were written directly
from the RFCs. Contributions must not port test definitions, schemas or protocols from other
HTTP test suites.

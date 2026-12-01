# Writing Mecone tests

Mecone tests are YAML. A suite is a directory, a group is a file in it, and a test is an entry
in a group. The built-in suites live in [`suites/`](../suites) and are embedded in the binary.
Point `-suites-dir` at a directory with the same layout to run your own.

```text
suites/
  caching/
    suite.yaml        # describes the suite
    storage.yaml      # group "storage"
    freshness.yaml    # group "freshness"
```

Files decode strictly. A misspelled field is a load error, not a silently ignored key, and
every test is validated before anything runs. `mecone list -suites-dir <dir>` is the quickest
way to check your files.

## Suites and groups

`suite.yaml`:

```yaml
id: caching            # must equal the directory name
title: HTTP Caching
description: How a shared cache stores, reuses and validates responses, per RFC 9111.
```

A group file:

```yaml
group: storage         # must equal the file name, without .yaml
title: Storing responses
description: Whether the proxy keeps a response for reuse, and when it must not.
refs: [RFC9111#3]      # inherited by tests that cite no refs of their own
protocols: [h1]        # optional: inherited by tests that name no protocols of their own
tests:
  - ...
```

## Tests

| Field | Required | Meaning |
|---|---|---|
| `id` | yes | Unique across every suite; lowercase kebab-case. Start it with the group name (`storage-no-store`). |
| `title` | yes | One sentence stating the behavior being checked, phrased as a fact about a correct proxy |
| `level` | yes | `must`, `should`, `may` or `info`; see [Choosing a level](#choosing-a-level) |
| `refs` | yes* | Sections the test exercises, as `RFC<number>#<section>`, such as `RFC9111#5.2.2.5`. Work that is not yet an RFC is cited as an Internet-Draft with its revision, such as `draft-ietf-httpbis-no-vary-search-11#7`; a test that cites one must be `info`. *May be inherited from the group. |
| `protocols` | no | Client protocols the test applies to (`h1`, `h2`, `h2c`, `h3`); default is all, or the group's |
| `requires` | no | IDs of tests that must pass (on the same protocol) for this one to be meaningful |
| `isolated` | no | `true` runs the test by itself, after every ordinary test has finished; see [Tests that run alone](#tests-that-run-alone) |
| `responses` | no | Named responses the origin can give; see below |
| `steps` | yes | The exchange, in order; at least one step must send a request |
| `any_step` | no | Expectations that at least one of several steps must meet; see [One of several steps](#one-of-several-steps) |

## Responses

```yaml
responses:
  cacheable:
    status: 200                      # default 200; 1xx goes in interim
    headers:                         # "Name: value" lines; order and repeats are kept
      - "Cache-Control: max-age=3600"
      - 'ETag: "v1"'
      - "Last-Modified: ${now-1h}"
    body: hello                      # or body_size: N for N predictable bytes (0-9a-z repeating)
    ranges: true                     # serve bytes Range requests (206/416) from this body
    ignore_conditionals: true        # send 200 even when If-None-Match/If-Modified-Since match
    interim:                         # 1xx responses sent first
      - status: 103
        headers: ["Link: </style.css>; rel=preload; as=style"]
    trailers: ["Mecone-Checksum: abc123"]
    delay: 2s                        # wait before responding
    disconnect: true                 # abort the connection instead of responding
    omit_date: true                  # send no Date field
    encoding: gzip                   # compress the body and label it Content-Encoding: gzip
    chunk_size: 1024                 # send the body in pieces of this size, with no Content-Length
    chunk_delay: 100ms               # pause after each piece
    truncate_after: 500              # send only this much of the body, then drop the connection
```

`truncate_after` declares the whole length and delivers part of it; with `chunk_size`, the
response instead loses its final chunk. Either way the response is incomplete, and a proxy must
not pass it on, or store it, as if it were whole.

A response can instead be given as `raw`: bytes written to the connection exactly as they are,
in place of anything a well-behaved server would send. This is how a test sends a malformed or
legacy message, such as an HTTP/1.0 response that ends when the connection closes. Nothing else
may be set beside `raw` except `delay`, and it needs an HTTP/1.x connection from the proxy to the
origin.

```yaml
responses:
  legacy:
    raw: "HTTP/1.0 200 OK\r\nContent-Type: text/plain\r\n\r\nhello"
```

When a test defines one response, every request step uses it. When it defines several, each
request step names one with `respond_with`. A test with no responses gets an empty `200`.

Unless `ignore_conditionals` is set, the origin answers a matching `If-None-Match` (weak
comparison) or `If-Modified-Since` with `304`, like a real server.

### Templates

In any header value, in a step's `path` and `query`, and anywhere in a `raw` response, these are
replaced when the message is built: response headers when the origin builds the response, request headers when the client
sends the request.

| Template | Becomes |
|---|---|
| `${now}`, `${now+DURATION}`, `${now-DURATION}` | An HTTP-date (IMF-fixdate), offset by a Go duration such as `90s` or `1h30m` |
| `${now|rfc850}`, `${now-1h|asctime}` | The same instant in one of the two obsolete date formats a recipient must still accept |
| `${repeat:N:text}` | `text` repeated N times, for fields and targets too long to write out; at most 1 MiB |
| `${test_path}` | The path of the test's own URL, for fields that name a resource: `Location: ${test_path}/other` |
| `${pause:DURATION}` | Only in `raw`, of a response or a request: what comes before it is sent, then nothing for that long, then the rest |
| `${host}`, `${step}` | Only in a raw request: the proxy's host and port, and the step's number, for the `Host` and `Mecone-Step` fields it has to write itself |
| `${scheme}` | In a frame's fields: `http` or `https`, for the `:scheme` of a request written out in full |
| `${content_length}` | Only in a raw request: the number of bytes after its header section, for content whose length depends on other templates |

## Steps

A step is either a pause or a request.

```yaml
steps:
  - arrange: true                     # a request that only sets up state
    respond_with: cacheable
    expect: {forwarded: true}
  - wait: 2s                          # let the stored response go stale
  - method: GET                       # default GET
    path: /asset.css                  # appended to the test's URL; optional
    query: v=1                        # optional
    headers: ['If-None-Match: "v1"']
    body: ""                          # request content; or body_size: N for N predictable bytes
    chunked: true                     # send the content without declaring its length
    trailers: ["X-Sum: abc"]          # sent after chunked content
    expect:
      status: 304
      forwarded: false
```

Adjacent request steps with `parallel: true` start concurrently. Use this for
requirements involving collapsed forwarding or simultaneous cache access;
expectations and origin responses still belong to each step independently.

```yaml
steps:
  - parallel: true
    headers: ["X-Mecone-Select: alpha"]
    respond_with: alpha
  - parallel: true
    headers: ["X-Mecone-Select: beta"]
    respond_with: beta
```

**`over`** sends one step over another client protocol than the one the test is running on:
`over: h1` in a test running over `h2` sends that step in cleartext HTTP/1.1, to whichever of
the proxy's listeners speaks it. It is for what must not carry from one protocol or scheme to
another, such as a response stored for an `http` URI being served for the `https` one. A target
that is not being tested over the named protocol skips the test.

### Requests written as bytes

A well-behaved client cannot send a malformed request, and it repairs or hides much of what a
malformed response contains. For tests about either, a step gives its request as `raw`: bytes
written to a connection of their own exactly as they are, in place of `method`, `path`,
`headers` and the rest. A test with a raw step is written in HTTP/1.x and says
`protocols: [h1]`, or sits in a group that does.

```yaml
steps:
  - raw: "GET ${test_path} HTTP/1.1\r\nHost: ${host}\r\nMecone-Step: ${step}\r\nX-Bad : 1\r\n\r\n"
    expect:
      status: 400
      forwarded: false
```

Nothing is added for you. A request that should reach the origin and be counted for its step
has to carry `Host: ${host}` and `Mecone-Step: ${step}` itself; leaving one out is how the tests
about a missing `Host` are written. `raw` may be a list of requests, which are written one after
another without waiting for replies, as a pipelining client does.

The replies are read by a parser that forgives nothing, and three expectations exist for what it
sees:

| Key | Meaning |
|---|---|
| `well_formed` | `true`: everything the proxy wrote was valid HTTP/1.x (line endings, field syntax, one kind of framing, valid chunks) and nothing followed the last reply |
| `replies` | One expectation per reply, in order, when the step sent several requests |
| `no_interim` | `true`: no 1xx response came before the final one; usable on any step |

On a raw step `connection_close: true` means the proxy really closed the connection, not only
that it said it would. The step's other expectations describe the first reply. A request the
proxy never answers costs five seconds, then fails its step unless it says `may_fail`.

### Requests written as frames

For HTTP/2 and HTTP/3 the same need is met by `frames`: the step describes each frame, and it
is written as described, whether or not a correct client could send it. A test with a frames
step names only `h2`, `h2c` and `h3` in `protocols`.

```yaml
steps:
  - frames:
      - {type: headers, stream: 1, request: GET, end_stream: true, fields: ["Upper-Case: 1"]}
    expect:
      forwarded: false
      h2: {rejected: true}
```

| Frame key | Meaning |
|---|---|
| `type` | `headers`, `continuation`, `data`, `settings`, `ping`, `window_update`, `rst_stream`, `priority`, `goaway`, or the number of a type the protocol does not define |
| `stream` | The stream the frame is for; zero is the connection |
| `request` | On a `headers` frame, a method: the frame starts with the pseudo-header fields of that request for the test's own URL, and its `mecone-step` field |
| `fields` | Field lines, compressed in the order and spelling written; nothing is lowercased or checked |
| `data`, `data_size` | A `data` frame's content, written out or generated |
| `end_stream`, `end_headers`, `ack` | The flags of those names; `end_headers` is on unless set to `false` |
| `flags`, `payload` | The frame's flags and payload outright, for a frame that has to be wrong in a way the keys above cannot say |
| `settings`, `value` | The parameters of a `settings` frame, as `{id, value}` pairs, and the one number a `window_update`, `rst_stream`, `goaway` or `priority` frame carries |
| `pause`, `repeat` | Stall after the frame; write it that many times |

Beside `frames`, a step may set `preface` to replace what a client sends before any frame.

What the step expects of the connection goes under `h2`:

| Key | Meaning |
|---|---|
| `rejected` | The request was treated as malformed: its stream reset, the connection ended with an error, or an error status sent back |
| `stream_error`, `connection_error` | The error codes, by name, one of which the stream must have been reset with or the connection ended with. A connection closed with no GOAWAY counts as ended |
| `error` | Error codes for a fault that may be answered at either level |
| `settings_acked`, `ping_acked` | The client's SETTINGS and PING were acknowledged |
| `no_push` | The proxy sent no PUSH_PROMISE |

A step whose `h2` expects a refusal is satisfied by a request that gets no response; its other
expectations describe the response on the first stream it opened, when there is one.

**Over HTTP/3** a frames step may hold only `headers` and `data` frames, which is all the two
protocols have in common: each stream it names becomes a request stream carrying those field
sections and that content. That is enough for every rule about malformed messages, which HTTP/2
and HTTP/3 share, so those tests name all three protocols and run over each. Rules about
HTTP/2's own frames stay with `h2` and `h2c`.

**`arrange`** marks a step whose only job is to set up the scenario. If its expectations fail
(or its request fails), the outcome is *inconclusive* rather than *fail*: the proxy never got
into the state the test is about.

## Expectations

| Field | Checks |
|---|---|
| `status` | The response status, as a code or a list of acceptable codes: `status: [200, 416]` |
| `headers` | Response header lines (see matching below) |
| `headers_absent` | Field names that must not be in the response |
| `body` | Exact response body |
| `interim` | 1xx statuses the client must have received, in this order (others may be interleaved) |
| `trailers` | Trailer field lines (see matching below) |
| `forwarded` | `true`: the proxy must contact the origin for this step. `false`: it must answer by itself. |
| `forwarded_headers` | Header lines the origin must have received |
| `forwarded_headers_absent` | Field names the origin must not have received |
| `forwarded_method` | The method the origin must have received, or a list of acceptable ones: `forwarded_method: [HEAD, GET]` |
| `forwarded_target` | The path and query the origin must have received, written from the test's own URL onward; see below |
| `forwarded_count` | How many times the origin must have received this step's request: a number, or `{min: 1, max: 2}` with either bound left out |
| `unsolicited_count` | How many requests the origin may have received for this test that no step sent, such as a cache's background revalidation |
| `header_lines` | How many separate lines a response field must arrive on: `header_lines: {Set-Cookie: 2}`; see [Beyond the fields](#beyond-the-fields) |
| `same_as` | Response fields that must carry what they carried on an earlier step: `same_as: {step: 1, headers: [Date]}` |
| `body_size` | The length the response body must have |
| `body_of` | The name of the scripted response whose body this one must equal, byte for byte as the origin sent it; for bodies too large to write out |
| `content_of` | The name of the scripted response whose content this body must hold once the content coding the response names (`gzip`) is removed; see [Beyond the fields](#beyond-the-fields) |
| `body_parts_of` | The name of the scripted response this `multipart/byteranges` body is made of ranges of: each part must hold the bytes its `Content-Range` claims. `body_parts` bounds how many parts there are |
| `http_version` | The response's version, such as `HTTP/1.1`; may be a `~regexp` |
| `connection_close` | `true`: the response must end the connection. `false`: it must leave it open. |
| `elapsed` | How long the request may take, as `{min: 1s}`, `{max: 500ms}` or both; see [Time](#time) |
| `forwarded_body` | The content the origin must have received (compared against its first 4 KiB) |
| `forwarded_body_size` | The length of the content the origin must have received |
| `forwarded_body_intact` | `true`: the origin must have received exactly the content the step sent, compared by length and digest, so it works for content of any size |
| `forwarded_trailers` | Trailer lines the origin must have received |
| `forwarded_version` | The version of the request the origin received; may be a `~regexp` |
| `forwarded_header_lines` | How many separate lines a field must have reached the origin on |
| `any_of` | Alternatives, at least one of which must hold in full; see below |
| `must_fail` | `true` requires the request to fail before a complete response arrives. Nothing may be expected of the response beside it; what the origin saw still is checked |
| `may_fail` | `true` accepts a request that fails before any response arrives, such as a connection the proxy resets. The response is then not checked; what the origin saw still is |

Header and trailer lines are matched against the *combined* field value (all lines of that
name joined with `, `):

| Line | Passes when |
|---|---|
| `Via` | the field is present |
| `Cache-Control: max-age=60` | the combined value equals `max-age=60` |
| `Age: ~^[0-9]+$` | the combined value matches the regular expression after `~` |
| `ETag: !"v1"` | the combined value is anything else, or the field is absent |
| `ETag: !~^W/` | the combined value does not match, or the field is absent |

A request that fails at the transport level (reset, timeout, malformed response) fails its step,
unless the step says that it may (`may_fail`) or must (`must_fail`).

### Beyond the fields

Matching the combined value cannot tell two lines from one merged line, and for `Set-Cookie`
that difference is the whole requirement. `header_lines` and `forwarded_header_lines` count the
lines instead, each as a number or `{min, max}`.

`Transfer-Encoding` can be matched like any other field, in a response and in what the origin
received, even though it describes the connection rather than the message.

`body_of` and `content_of` answer different questions about a response whose origin set
`encoding: gzip`. `body_of` asks whether the bytes are the ones the origin sent, which is what
`no-transform` requires. `content_of` asks whether the content survived, whoever compressed or
decompressed it along the way: it removes the coding the response names and compares what is
left, so it also checks a proxy that compresses by itself.

`same_as` compares a response with an earlier one in the same test, for values no test can
write down in advance: a reused response must carry the `Date` the origin first sent, whatever
that was.

### Time

No test is judged on how long it took, with one exception. `elapsed` bounds the time from
sending a request to reading the last of its response, for the requirements that are about time:
a cache that serves a stale response while revalidating must not make the client wait for the
origin. Keep the bound far from what either behavior produces: if the origin delays three
seconds, expect the answer within one. A test whose outcome depends on a few milliseconds is a
test of the machine it ran on.

### What reached the origin

`forwarded_headers`, `forwarded_method` and `forwarded_target` describe the first request this
step caused to arrive at the origin. `forwarded_target` is compared with what the origin received
after the part every test's traffic shares, so a step with `path: /a%2Fb` and `query: x=1` is
checked with `forwarded_target: "/a%2Fb?x=1"`. It takes the same `~` and `!` forms as a header
value.

A step's `path` is sent exactly as written: percent-encoding, repeated slashes and dot segments
all reach the proxy untouched, and the origin logs what it received without cleaning it. That is
what makes "a proxy must not modify the path" testable.

```yaml
steps:
  - path: /a%2Fb//c/./d
    query: b=2&a=1
    expect:
      forwarded_method: GET
      forwarded_target: "/a%2Fb//c/./d?b=2&a=1"
      forwarded_count: 1
```

Counts are read from the origin's log after every step has finished. A request a proxy makes on
its own, such as a background revalidation, can arrive later than the response that triggered it,
so a test that counts requests ends with a `wait` long enough for them to land.

### Alternatives

Some requirements leave a server a choice. `any_of` lists the acceptable outcomes, each written
as an expectation of its own; the step passes when one of them holds in full. Anything written
beside `any_of` is required whichever alternative holds.

```yaml
expect:
  headers_absent: [Content-Encoding]
  any_of:
    - status: 416
      headers: ["Content-Range: bytes */20"]
    - status: 200
      body: 0123456789abcdefghij
```

An alternative cannot hold alternatives of its own.

### One of several steps

Some things only one of a set of concurrent requests can show, and which one is not up to the
test: when a cache collapses three requests into one fetch, two of them waited and one did not.
`any_step`, beside `steps`, holds an expectation that at least one of the listed steps must meet
in full. Each step still has its own `expect` for what all of them owe.

```yaml
steps:
  - parallel: true
    expect: {status: 200}
  - parallel: true
    expect: {status: 200}
any_step:
  - steps: [1, 2]
    expect:
      headers: ['Cache-Status: ~collapsed']
```

## Tests that run alone

Tests normally run side by side, each under its own URL, and cannot see one another. One kind of
test breaks that: a test whose origin misbehaves can change how the proxy treats the origin for a
while. A proxy that sees the origin drop a connection may answer the next few requests with an
error of its own, without contacting the origin at all, and those requests belong to other tests.

So a test whose origin drops the connection (`disconnect: true`), cuts a response short
(`truncate_after`) or sends bytes of its own (`raw`) is run by itself, once every
ordinary test has finished, and such tests run one at a time. Nothing needs writing for that. A
test that disturbs the proxy in some other way asks for the same treatment with `isolated: true`,
and a test that `requires` one of these runs alone as well.

Before each of these tests Mecone asks the proxy for something only the origin can supply, and
waits, for up to thirty seconds, until it gets it. A proxy that will not recover in that time may
still be refusing to contact the origin when the test starts, so these tests should not assume
their request is forwarded. `forwarded_count: {max: 1}` says "not twice" without
saying "once".

## Choosing a level

Pick the level from the specification text, not from how important the behavior feels.

- `must`: the RFC says MUST, MUST NOT, REQUIRED or SHALL, and a conforming intermediary has no
  choice.
- `should`: the RFC says SHOULD or RECOMMENDED.
- `may`: optional behavior a good implementation offers, such as reusing a fresh response.
  Caching itself is optional, so "the cache reused it" is `may`. "The cache didn't reuse what it
  mustn't" is `must`.
- `info`: behavior worth recording that the RFCs don't judge.

Only published standards are scored. A test that cites an Internet-Draft, by itself or through
its group, has to be `info`, and the suites will not load otherwise: what a draft asks for today
may not be what the RFC asks for, and no product should lose points to it in the meantime. When
the draft is published, cite the RFC and give the test the level its text calls for.

When a requirement only applies once an optional capability is present (for example, "a
response served from cache carries `Age`"), write the capability as its own `may` test and have
the requirement test `require` it. Proxies without the capability are then *skipped* rather
than failed.

## Style

- One behavior per test; titles are specific facts ("… is never reused", "… carries an Age
  header").
- Write tests from the RFC text. Don't copy definitions, wording or structure from other test
  suites; Mecone must remain an independent, Apache-licensed work.
- Keep responses minimal: only the headers the behavior depends on.
- Prefer `forwarded` to guessing from response headers. The origin log is authoritative.
- `forwarded: true` says the origin was contacted, not that the client got what the origin
  sent. A cache can answer from storage and contact the origin in the background. When the
  requirement is "the stale response is not served", give the step a response of its own with a
  different body and expect that body.

## Checklist

1. `mecone list -suites-dir suites` loads without errors.
2. `mecone run -tests <your-id>` gives the expected outcome with no proxy.
3. Add the expected outcomes against a bare origin and a non-caching `httputil.ReverseProxy` to
   `suites/suites_test.go` when they are well defined.

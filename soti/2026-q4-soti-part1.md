# State of the Industry Report - Q4 2026, part 1 - product updates

- Targets: 9
- Tool: mecone v1.1.0 (built with go1.27.4, module go 1.26.8)
- Tests: 117 (Q3 2026 tests, suites as of 168ee3a, fingerprint 4d513ebc337b)
- Finished: 2026-11-30T21:33:23Z

This is the first of two State of the Industry reports for Q4 2026. It tests the newest release
of each product with exactly the tests the Q3 2026 report used, on the same configuration, so
every change in a score below comes from the product and not from the measurement.

Part 2 runs a larger set of tests against these same product versions and is compared with this
report rather than with Q3, so every change there comes from the tests. Read together, the two
reports keep what the products did apart from what Mecone learned to check.

The table of changes lists each product, then each of its suites. "Change" is the difference in
score, in points. "Change %" is that difference as a share of the Q3 score.

This configuration was run eight times, and the run reported here is the last of them. Six of
the nine targets gave identical outcomes every time they were tested. Envoy, Varnish and Squid
did not, and their scores moved by up to three points between identical runs. The notes on
those three say which tests vary and why. A change of that size for one of them, in this
report or against Q3, is not evidence that the product changed.

| Target | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |
|---|---|---|---|---|---|---|---|
| Trickster (cache) 2.2.2 | 99 | 75/75 (100.0%) | 8/8 (100.0%) | 31/32 (96.9%) | 0 | 2 | 0 |
| Trickster (proxy, no cache) 2.2.2 | 98 | 59/59 (100.0%) | 5/5 (100.0%) | 10/22 (45.5%) | 1 | 30 | 0 |
| Squid 7.2 | 93 | 65/69 (94.2%) | 7/7 (100.0%) | 23/31 (74.2%) | 0 | 10 | 0 |
| Traefik 3.8.0 | 92 | 54/57 (94.7%) | 5/5 (100.0%) | 6/20 (30.0%) | 0 | 35 | 0 |
| Apache Traffic Server 10.2.1 | 87 | 58/65 (89.2%) | 5/7 (71.4%) | 17/26 (65.4%) | 2 | 17 | 0 |
| HAProxy 3.4.8 | 86 | 57/64 (89.1%) | 5/6 (83.3%) | 9/26 (34.6%) | 0 | 21 | 0 |
| Envoy 1.40.2 | 85 | 54/62 (87.1%) | 4/6 (66.7%) | 13/25 (52.0%) | 2 | 22 | 0 |
| Varnish 9.1.0 | 75 | 51/67 (76.1%) | 5/8 (62.5%) | 16/26 (61.5%) | 2 | 14 | 0 |
| Nginx 1.30.8 | 70 | 45/63 (71.4%) | 5/6 (83.3%) | 12/26 (46.2%) | 1 | 21 | 0 |

> **Note:** For a fair baseline, all targets are tested with default settings (beyond configuring listener ports). Config tuning may improve or worsen a target's score compared to its baseline configs.

## Changes since 2026 Q3

- Tests: 117, the same test IDs as the baseline, which predates test fingerprints.
- Client protocols: h1, unchanged.
- Product versions: changed for 9 of 9 targets.

| Target | Suite | Version | Score | Previous version | Previous score | Change | Change % |
|---|---|---|---|---|---|---|---|
| Trickster (cache) | - | 2.2.2 | 99 | 2.1.0 | 99 | 0 | 0.0% |
|  | cache-status | - | 100 | - | 100 | 0 | 0.0% |
|  | caching | - | 99 | - | 99 | 0 | 0.0% |
|  | intermediary | - | 100 | - | 100 | 0 | 0.0% |
|  | ranges | - | 100 | - | 100 | 0 | 0.0% |
|  | semantics | - | 100 | - | 100 | 0 | 0.0% |
|  | targeted | - | 100 | - | 100 | 0 | 0.0% |
| Trickster (proxy, no cache) | - | 2.2.2 | 98 | 2.1.0 | 98 | 0 | 0.0% |
|  | cache-status | - | 100 | - | 100 | 0 | 0.0% |
|  | caching | - | 97 | - | 97 | 0 | 0.0% |
|  | intermediary | - | 100 | - | 100 | 0 | 0.0% |
|  | ranges | - | 100 | - | 100 | 0 | 0.0% |
|  | semantics | - | 100 | - | 100 | 0 | 0.0% |
|  | targeted | - | 90 | - | 90 | 0 | 0.0% |
| Squid | - | 7.2 | 93 | 6.6 | 93 | 0 | 0.0% |
|  | cache-status | - | 75 | - | 75 | 0 | 0.0% |
|  | caching | - | 93 | - | 93 | 0 | 0.0% |
|  | intermediary | - | 89 | - | 89 | 0 | 0.0% |
|  | ranges | - | 100 | - | 100 | 0 | 0.0% |
|  | semantics | - | 100 | - | 100 | 0 | 0.0% |
|  | targeted | - | 96 | - | 96 | 0 | 0.0% |
| Traefik | - | 3.8.0 | 92 | 3.7.13 | 92 | 0 | 0.0% |
|  | cache-status | - | 0 | - | 0 | 0 | - |
|  | caching | - | 97 | - | 97 | 0 | 0.0% |
|  | intermediary | - | 63 | - | 63 | 0 | 0.0% |
|  | ranges | - | 100 | - | 100 | 0 | 0.0% |
|  | semantics | - | 100 | - | 100 | 0 | 0.0% |
|  | targeted | - | 90 | - | 90 | 0 | 0.0% |
| Apache Traffic Server | - | 10.2.1 | 87 | 10.2.0 | 87 | 0 | 0.0% |
|  | cache-status | - | 0 | - | 0 | 0 | - |
|  | caching | - | 88 | - | 88 | 0 | 0.0% |
|  | intermediary | - | 66 | - | 66 | 0 | 0.0% |
|  | ranges | - | 100 | - | 100 | 0 | 0.0% |
|  | semantics | - | 100 | - | 100 | 0 | 0.0% |
|  | targeted | - | 96 | - | 96 | 0 | 0.0% |
| HAProxy | - | 3.4.8 | 86 | 3.4.4 | 86 | 0 | 0.0% |
|  | cache-status | - | 0 | - | 0 | 0 | - |
|  | caching | - | 95 | - | 95 | 0 | 0.0% |
|  | intermediary | - | 24 | - | 24 | 0 | 0.0% |
|  | ranges | - | 95 | - | 95 | 0 | 0.0% |
|  | semantics | - | 100 | - | 100 | 0 | 0.0% |
|  | targeted | - | 96 | - | 96 | 0 | 0.0% |
| Envoy | - | 1.40.2 | 85 | 1.39.1 | 84 | +1 | +1.2% |
|  | cache-status | - | 0 | - | 0 | 0 | - |
|  | caching | - | 89 | - | 88 | +1 | +1.1% |
|  | intermediary | - | 39 | - | 39 | 0 | 0.0% |
|  | ranges | - | 100 | - | 100 | 0 | 0.0% |
|  | semantics | - | 100 | - | 100 | 0 | 0.0% |
|  | targeted | - | 96 | - | 95 | +1 | +1.1% |
| Varnish | - | 9.1.0 | 75 | 9.0.3 | 73 | +2 | +2.7% |
|  | cache-status | - | 0 | - | 0 | 0 | - |
|  | caching | - | 75 | - | 75 | 0 | 0.0% |
|  | intermediary | - | 57 | - | 57 | 0 | 0.0% |
|  | ranges | - | 72 | - | 58 | +14 | +24.1% |
|  | semantics | - | 100 | - | 100 | 0 | 0.0% |
|  | targeted | - | 96 | - | 96 | 0 | 0.0% |
| Nginx | - | 1.30.8 | 70 | 1.30.4 | 70 | 0 | 0.0% |
|  | cache-status | - | 0 | - | 0 | 0 | - |
|  | caching | - | 75 | - | 75 | 0 | 0.0% |
|  | intermediary | - | 23 | - | 23 | 0 | 0.0% |
|  | ranges | - | 72 | - | 72 | 0 | 0.0% |
|  | semantics | - | 100 | - | 100 | 0 | 0.0% |
|  | targeted | - | 96 | - | 96 | 0 | 0.0% |

## Notes

- `storage-method-in-cache-key`: This test is stricter than RFC 9111 section 4 requires. It fails a cache that answers a HEAD request by fetching the complete response and then reuses that response for a later GET, which the specification allows. It is left unchanged here so that this report stays comparable with Q3, and it is corrected in part 2.

## Nginx 1.30.8

- Target: http://127.0.0.1:61941
- Image: nginx:1.30.8-alpine@sha256:8eb04fe3b385090e9aa02961f77398ad09b6bf33ab07f6669a5bb7acce22c0d3
- Client protocols: h1

| Suite | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |
|---|---|---|---|---|---|---|---|
| overall | 70 | 45/63 (71.4%) | 5/6 (83.3%) | 12/26 (46.2%) | 1 | 21 | 0 |
| cache-status | 0 | - | - | 0/1 (0.0%) | 0 | 6 | 0 |
| caching | 75 | 31/41 (75.6%) | 5/5 (100.0%) | 9/19 (47.4%) | 1 | 5 | 0 |
| intermediary | 23 | 2/8 (25.0%) | 0/1 (0.0%) | 0/2 (0.0%) | 0 | 2 | 0 |
| ranges | 72 | 5/7 (71.4%) | - | 3/3 (100.0%) | 0 | 0 | 0 |
| semantics | 100 | 4/4 (100.0%) | - | - | 0 | 2 | 0 |
| targeted | 96 | 3/3 (100.0%) | - | 0/1 (0.0%) | 0 | 6 | 0 |

### Findings

- `cache-status-is-present` [h1] MAY, fail — [RFC9211#2](https://www.rfc-editor.org/rfc/rfc9211#section-2): step 1: response field Cache-Status is missing
- `directives-request-no-cache-forces-validation` [h1] MAY, fail — [RFC9111#5.2.1.4](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.4): step 2: the proxy answered without contacting the origin, but it must forward this request
- `directives-request-only-if-cached` [h1] MAY, fail — [RFC9111#5.2.1.7](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.7): step 1: status is 200, want 504; step 1: the origin received this request 1 time(s), but the proxy must answer it itself
- `freshness-age-on-reuse` [h1] MUST, fail — [RFC9111#4](https://www.rfc-editor.org/rfc/rfc9111#section-4), [RFC9111#5.1](https://www.rfc-editor.org/rfc/rfc9111#section-5.1): step 3: response field Age is missing
- `freshness-upstream-age-counts` [h1] MUST, fail — [RFC9111#4.2.3](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.3), [RFC9111#4.2.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.4): step 2: the proxy answered without contacting the origin, but it must forward this request
- `freshness-request-max-age-zero-forces-reuse-check` [h1] MAY, fail — [RFC9111#5.2.1.1](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.1): step 3: the proxy answered without contacting the origin, but it must forward this request
- `freshness-request-min-fresh-is-honored` [h1] MAY, fail — [RFC9111#5.2.1.3](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.3): step 2: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-removes-every-vary-variant` [h1] MUST, inconclusive — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 4: body is "alpha before update", want "alpha after update"; step 4: the proxy answered without contacting the origin, but it must forward this request; step 5: body is "beta before update", want "beta after update"; step 5: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-auth-write-removes-shared-response` [h1] MUST, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5), [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: body is "before update", want "after update"; step 3: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-unsafe-method-invalidates-target-uri` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-delete-invalidates-target-uri` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-put-invalidates-target-uri` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-unknown-method-invalidates-target-uri` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: the proxy answered without contacting the origin, but it must forward this request
- `stale-while-revalidate-serves-stale` [h1] MAY, fail — [RFC5861#3](https://www.rfc-editor.org/rfc/rfc5861#section-3): step 3: body is "the updated body", want "the original body"
- `stale-if-error-serves-stale` [h1] MAY, fail — [RFC5861#4](https://www.rfc-editor.org/rfc/rfc5861#section-4): step 3: status is 503, want 200; step 3: body is "the origin is unwell", want "the original body"
- `storage-replacement-renews-authorized-shareability` [h1] MUST, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5): step 4: the proxy answered without contacting the origin, but it must forward this request
- `storage-authorized-in-shared-cache` [h1] MUST, fail — [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3), [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5): step 2: the proxy answered without contacting the origin, but it must forward this request
- `storage-method-in-cache-key` [h1] MUST, fail — [RFC9111#4](https://www.rfc-editor.org/rfc/rfc9111#section-4): step 2: the proxy answered without contacting the origin, but it must forward this request
  - Note: This test is stricter than RFC 9111 section 4 requires. It fails a cache that answers a HEAD request by fetching the complete response and then reuses that response for a later GET, which the specification allows. It is left unchanged here so that this report stays comparable with Q3, and it is corrected in part 2.
- `storage-request-no-store` [h1] MAY, fail — [RFC9111#5.2.1.5](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.5): step 2: the proxy answered without contacting the origin, but it must forward this request
- `validation-revalidates-stale-with-etag` [h1] MAY, fail — [RFC9111#4.3.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.1): step 3: forwarded field If-None-Match is missing
- `validation-answers-matching-if-modified-since` [h1] MAY, fail — [RFC9111#4.3.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.2), [RFC9110#13.1.3](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.3): step 2: status is 200, want 304; step 2: body is "dated body", want ""
- `validation-revalidates-stale-with-last-modified` [h1] MAY, fail — [RFC9111#4.3.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.1), [RFC9110#13.1.3](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.3): step 3: forwarded field If-Modified-Since is missing
- `forwarding-drops-connection-options` [h1] MUST, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1): step 1: forwarded field X-Mecone-Hop is "1", but must be absent
- `forwarding-adds-via` [h1] MUST, fail — [RFC9110#7.6.3](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.3): step 1: forwarded field Via is missing
- `forwarding-relays-early-hints` [h1] MUST, fail — [RFC9110#15.2](https://www.rfc-editor.org/rfc/rfc9110#section-15.2), [RFC8297](https://www.rfc-editor.org/rfc/rfc8297): step 1: 1xx responses received were [], want [103] in that order
- `forwarding-relays-trailers` [h1] MAY, fail — [RFC9110#6.5](https://www.rfc-editor.org/rfc/rfc9110#section-6.5): step 1: trailer field Mecone-Checksum is missing
- `forwarding-drops-proxy-connection` [h1] SHOULD, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1): step 1: forwarded field Proxy-Connection is "keep-alive", but must be absent
- `forwarding-adds-via-to-responses` [h1] MAY, fail — [RFC9110#7.6.3](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.3): step 1: response field Via is missing
- `forwarding-max-forwards-zero-stops-here` [h1] MUST, fail — [RFC9110#7.6.2](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.2): step 1: the origin received this request 1 time(s), but the proxy must answer it itself
- `forwarding-max-forwards-is-decremented` [h1] MUST, fail — [RFC9110#7.6.2](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.2): step 1: forwarded field Max-Forwards is "5", want a match for ^[0-4]$
- `forwarding-connection-scoped-cache-control-is-dropped` [h1] MUST, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1), [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3): step 2: response field Cache-Control is "max-age=3600", but must be absent; step 2: the proxy answered without contacting the origin, but it must forward this request
- `request-range-is-ignored-on-head` [h1] MUST, fail — [RFC9110#14.2](https://www.rfc-editor.org/rfc/rfc9110#section-14.2): step 1: status is 206, want 200; step 1: response field Content-Range is "bytes 0-4/20", but must be absent
- `ranges-stored-if-range-mismatch-needs-full-response` [h1] MUST, fail — [RFC9110#13.1.5](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.5), [RFC9110#14.2](https://www.rfc-editor.org/rfc/rfc9110#section-14.2): step 2: the proxy answered without contacting the origin, but it must forward this request
- `targeted-cdn-cache-control-is-used` [h1] MAY, fail — [RFC9213#2.2](https://www.rfc-editor.org/rfc/rfc9213#section-2.2), [RFC9213#3](https://www.rfc-editor.org/rfc/rfc9213#section-3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself

### Changes from baseline

No outcomes changed.

## HAProxy 3.4.8

- Target: http://127.0.0.1:61936
- Image: haproxy:3.4.8-alpine@sha256:8aa6458a9d22a8364a2d2ee9ce93de0cc4a2789e3cf63f0b44adc972863724d7
- Client protocols: h1

| Suite | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |
|---|---|---|---|---|---|---|---|
| overall | 86 | 57/64 (89.1%) | 5/6 (83.3%) | 9/26 (34.6%) | 0 | 21 | 0 |
| cache-status | 0 | - | - | 0/1 (0.0%) | 0 | 6 | 0 |
| caching | 95 | 41/42 (97.6%) | 5/5 (100.0%) | 8/19 (42.1%) | 0 | 5 | 0 |
| intermediary | 24 | 2/8 (25.0%) | 0/1 (0.0%) | 1/2 (50.0%) | 0 | 2 | 0 |
| ranges | 95 | 7/7 (100.0%) | - | 0/3 (0.0%) | 0 | 0 | 0 |
| semantics | 100 | 4/4 (100.0%) | - | - | 0 | 2 | 0 |
| targeted | 96 | 3/3 (100.0%) | - | 0/1 (0.0%) | 0 | 6 | 0 |

### Findings

- `cache-status-is-present` [h1] MAY, fail — [RFC9211#2](https://www.rfc-editor.org/rfc/rfc9211#section-2): step 1: response field Cache-Status is missing
- `collapsing-range-waiters-receive-the-requested-extent` [h1] MUST, fail — [RFC9110#14.2](https://www.rfc-editor.org/rfc/rfc9110#section-14.2), [RFC9111#4](https://www.rfc-editor.org/rfc/rfc9111#section-4): step 2: status is 200, want 206; step 2: response field Content-Range is missing; step 2: body is "0123456789abcdefghij", want "01234"; step 3: status is 200, want 206; step 3: response field Content-Range is missing; step 3: body is "0123456789abcdefghij", want "01234"
- `directives-request-only-if-cached` [h1] MAY, fail — [RFC9111#5.2.1.7](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.7): step 1: status is 200, want 504; step 1: the origin received this request 1 time(s), but the proxy must answer it itself
- `freshness-duplicate-max-age-keeps-a-usable-first-value` [h1] MAY, fail — [RFC9111#4.2.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.1), [RFC9110#5.3](https://www.rfc-editor.org/rfc/rfc9110#section-5.3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `stale-while-revalidate-serves-stale` [h1] MAY, fail — [RFC5861#3](https://www.rfc-editor.org/rfc/rfc5861#section-3): step 3: body is "the updated body", want "the original body"
- `stale-if-error-serves-stale` [h1] MAY, fail — [RFC5861#4](https://www.rfc-editor.org/rfc/rfc5861#section-4): step 3: status is 503, want 200; step 3: body is "the origin is unwell", want "the original body"
- `storage-authorized-with-s-maxage` [h1] MAY, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5), [RFC9111#5.2.2.10](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.2.10): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-explicitly-fresh-404` [h1] MAY, fail — [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3), [RFC9111#4.2.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.2), [RFC9110#15.5.5](https://www.rfc-editor.org/rfc/rfc9110#section-15.5.5): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-explicitly-fresh-301` [h1] MAY, fail — [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3), [RFC9111#4.2.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.2), [RFC9110#15.4.2](https://www.rfc-editor.org/rfc/rfc9110#section-15.4.2): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `validation-revalidates-stale-with-etag` [h1] MAY, fail — [RFC9111#4.3.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.1): step 3: forwarded field If-None-Match is missing
- `validation-revalidates-stale-with-last-modified` [h1] MAY, fail — [RFC9111#4.3.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.1), [RFC9110#13.1.3](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.3): step 3: forwarded field If-Modified-Since is missing
- `vary-matching-fields-are-reused` [h1] MAY, fail — [RFC9111#4.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.1): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `vary-multiple-matching-fields-are-reused` [h1] MAY, fail — [RFC9111#4.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.1), [RFC9110#12.5.5](https://www.rfc-editor.org/rfc/rfc9110#section-12.5.5): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `forwarding-drops-connection-options` [h1] MUST, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1): step 1: forwarded field X-Mecone-Hop is "1", but must be absent
- `forwarding-adds-via` [h1] MUST, fail — [RFC9110#7.6.3](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.3): step 1: forwarded field Via is missing
- `forwarding-drops-fields-named-in-connection` [h1] MUST, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1): step 1: forwarded field Keep-Alive is "timeout=5", but must be absent
- `forwarding-drops-proxy-connection` [h1] SHOULD, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1): step 1: forwarded field Proxy-Connection is "keep-alive", but must be absent
- `forwarding-adds-via-to-responses` [h1] MAY, fail — [RFC9110#7.6.3](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.3): step 1: response field Via is missing
- `forwarding-max-forwards-zero-stops-here` [h1] MUST, fail — [RFC9110#7.6.2](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.2): step 1: the origin received this request 1 time(s), but the proxy must answer it itself
- `forwarding-max-forwards-is-decremented` [h1] MUST, fail — [RFC9110#7.6.2](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.2): step 1: forwarded field Max-Forwards is "5", want a match for ^[0-4]$
- `forwarding-connection-scoped-cache-control-is-dropped` [h1] MUST, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1), [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3): step 2: response field Cache-Control is "max-age=3600", but must be absent; step 2: the proxy answered without contacting the origin, but it must forward this request
- `request-matching-if-range-gets-partial-content` [h1] MAY, fail — [RFC9110#13.1.5](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.5), [RFC9110#14.2](https://www.rfc-editor.org/rfc/rfc9110#section-14.2): step 2: status is 200, want 206; step 2: response field Content-Range is missing; step 2: body is "0123456789abcdefghij", want "01234"
- `ranges-stored-suffix` [h1] MAY, fail — [RFC9110#14.1.2](https://www.rfc-editor.org/rfc/rfc9110#section-14.1.2), [RFC9110#15.3.7](https://www.rfc-editor.org/rfc/rfc9110#section-15.3.7): step 2: status is 200, want 206; step 2: response field Content-Range is missing; step 2: body is "0123456789abcdefghij", want "fghij"
- `ranges-stored-open-ended` [h1] MAY, fail — [RFC9110#14.1.2](https://www.rfc-editor.org/rfc/rfc9110#section-14.1.2), [RFC9110#15.3.7](https://www.rfc-editor.org/rfc/rfc9110#section-15.3.7): step 2: status is 200, want 206; step 2: response field Content-Range is missing; step 2: body is "0123456789abcdefghij", want "fghij"
- `targeted-cdn-cache-control-is-used` [h1] MAY, fail — [RFC9213#2.2](https://www.rfc-editor.org/rfc/rfc9213#section-2.2), [RFC9213#3](https://www.rfc-editor.org/rfc/rfc9213#section-3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself

### Changes from baseline

No outcomes changed.

## Traefik 3.8.0

- Target: http://127.0.0.1:61933
- Image: traefik:v3.8.0@sha256:00c9734983e74ae35a1fc18eaee9e9da13f3dde95c4e45b3b8c3b60e0dbd2d17
- Client protocols: h1

| Suite | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |
|---|---|---|---|---|---|---|---|
| overall | 92 | 54/57 (94.7%) | 5/5 (100.0%) | 6/20 (30.0%) | 0 | 35 | 0 |
| cache-status | 0 | - | - | 0/1 (0.0%) | 0 | 6 | 0 |
| caching | 97 | 37/37 (100.0%) | 4/4 (100.0%) | 4/15 (26.7%) | 0 | 15 | 0 |
| intermediary | 63 | 5/8 (62.5%) | 1/1 (100.0%) | 1/2 (50.0%) | 0 | 2 | 0 |
| ranges | 100 | 7/7 (100.0%) | - | 1/1 (100.0%) | 0 | 2 | 0 |
| semantics | 100 | 4/4 (100.0%) | - | - | 0 | 2 | 0 |
| targeted | 90 | 1/1 (100.0%) | - | 0/1 (0.0%) | 0 | 8 | 0 |

### Findings

- `cache-status-is-present` [h1] MAY, fail — [RFC9211#2](https://www.rfc-editor.org/rfc/rfc9211#section-2): step 1: response field Cache-Status is missing
- `directives-request-only-if-cached` [h1] MAY, fail — [RFC9111#5.2.1.7](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.7): step 1: status is 200, want 504; step 1: the origin received this request 1 time(s), but the proxy must answer it itself
- `freshness-future-expires-is-reused` [h1] MAY, fail — [RFC9111#4.2.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.1), [RFC9111#5.3](https://www.rfc-editor.org/rfc/rfc9111#section-5.3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `stale-while-revalidate-serves-stale` [h1] MAY, fail — [RFC5861#3](https://www.rfc-editor.org/rfc/rfc5861#section-3): step 3: body is "the updated body", want "the original body"
- `stale-if-error-serves-stale` [h1] MAY, fail — [RFC5861#4](https://www.rfc-editor.org/rfc/rfc5861#section-4): step 3: status is 503, want 200; step 3: body is "the origin is unwell", want "the original body"
- `storage-reuse-fresh` [h1] MAY, fail — [RFC9111#4.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.2): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-authorized-with-public` [h1] MAY, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5), [RFC9111#5.2.2.9](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.2.9): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-authorized-with-s-maxage` [h1] MAY, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5), [RFC9111#5.2.2.10](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.2.10): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-explicitly-fresh-404` [h1] MAY, fail — [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3), [RFC9111#4.2.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.2), [RFC9110#15.5.5](https://www.rfc-editor.org/rfc/rfc9110#section-15.5.5): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-explicitly-fresh-301` [h1] MAY, fail — [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3), [RFC9111#4.2.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.2), [RFC9110#15.4.2](https://www.rfc-editor.org/rfc/rfc9110#section-15.4.2): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `validation-revalidates-stale-with-etag` [h1] MAY, fail — [RFC9111#4.3.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.1): step 3: forwarded field If-None-Match is missing
- `validation-revalidates-stale-with-last-modified` [h1] MAY, fail — [RFC9111#4.3.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.1), [RFC9110#13.1.3](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.3): step 3: forwarded field If-Modified-Since is missing
- `forwarding-adds-via` [h1] MUST, fail — [RFC9110#7.6.3](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.3): step 1: forwarded field Via is missing
- `forwarding-adds-via-to-responses` [h1] MAY, fail — [RFC9110#7.6.3](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.3): step 1: response field Via is missing
- `forwarding-max-forwards-zero-stops-here` [h1] MUST, fail — [RFC9110#7.6.2](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.2): step 1: the origin received this request 1 time(s), but the proxy must answer it itself
- `forwarding-max-forwards-is-decremented` [h1] MUST, fail — [RFC9110#7.6.2](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.2): step 1: forwarded field Max-Forwards is "5", want a match for ^[0-4]$
- `targeted-cdn-cache-control-is-used` [h1] MAY, fail — [RFC9213#2.2](https://www.rfc-editor.org/rfc/rfc9213#section-2.2), [RFC9213#3](https://www.rfc-editor.org/rfc/rfc9213#section-3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself

### Changes from baseline

No outcomes changed.

## Envoy 1.40.2

- Target: http://127.0.0.1:61932
- Image: envoyproxy/envoy:v1.40.2@sha256:8de97e654644827d62afdbf7e1d3dc9fee01a8690d410dd1c63a30dc6b6cecbb
- Client protocols: h1

> **Note:** Envoy's outcomes vary from run to run. In every run, this one and Q3 included, Envoy left two requests unanswered until the client gave up after 30 seconds. Which tests those requests belong to changes each time: thirteen different tests were affected across eight runs of this configuration, and the score ranged from 83 to 85. A failure or an inconclusive result citing "context deadline exceeded" below is one of these.

| Suite | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |
|---|---|---|---|---|---|---|---|
| overall | 85 | 54/62 (87.1%) | 4/6 (66.7%) | 13/25 (52.0%) | 2 | 22 | 0 |
| cache-status | 0 | - | - | 0/1 (0.0%) | 0 | 6 | 0 |
| caching | 89 | 37/40 (92.5%) | 3/5 (60.0%) | 10/18 (55.6%) | 2 | 6 | 0 |
| intermediary | 39 | 3/8 (37.5%) | 1/1 (100.0%) | 0/2 (0.0%) | 0 | 2 | 0 |
| ranges | 100 | 7/7 (100.0%) | - | 3/3 (100.0%) | 0 | 0 | 0 |
| semantics | 100 | 4/4 (100.0%) | - | - | 0 | 2 | 0 |
| targeted | 96 | 3/3 (100.0%) | - | 0/1 (0.0%) | 0 | 6 | 0 |

### Findings

- `cache-status-is-present` [h1] MAY, fail — [RFC9211#2](https://www.rfc-editor.org/rfc/rfc9211#section-2): step 1: response field Cache-Status is missing
- `directives-request-only-if-cached` [h1] MAY, fail — [RFC9111#5.2.1.7](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.7): step 1: status is 200, want 504; step 1: the origin received this request 1 time(s), but the proxy must answer it itself
- `freshness-duplicate-max-age-uses-the-first` [h1] SHOULD, fail — [RFC9111#4.2.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.1), [RFC9110#5.3](https://www.rfc-editor.org/rfc/rfc9110#section-5.3): step 2: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-unsafe-method-invalidates-target-uri` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-delete-invalidates-target-uri` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-put-invalidates-target-uri` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-unknown-method-invalidates-target-uri` [h1] MUST, inconclusive — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 2: status is 400, want 204; step 2: the proxy answered without contacting the origin, but it must forward this request; step 3: the proxy answered without contacting the origin, but it must forward this request
- `stale-while-revalidate-serves-stale` [h1] MAY, fail — [RFC5861#3](https://www.rfc-editor.org/rfc/rfc5861#section-3): step 3: body is "the updated body", want "the original body"
- `stale-if-error-serves-stale` [h1] MAY, fail — [RFC5861#4](https://www.rfc-editor.org/rfc/rfc5861#section-4): step 3: status is 503, want 200; step 3: body is "the origin is unwell", want "the original body"
- `storage-authorized-with-public` [h1] MAY, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5), [RFC9111#5.2.2.9](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.2.9): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-authorized-with-s-maxage` [h1] MAY, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5), [RFC9111#5.2.2.10](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.2.10): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `validation-answers-matching-if-none-match` [h1] SHOULD, fail — [RFC9111#4.3.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.2), [RFC9110#13.1.2](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.2): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `validation-revalidates-stale-with-etag` [h1] MAY, fail — [RFC9111#4.3.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.1): step 3: request failed: Get "http://127.0.0.1:61932/t/e5a9c8f97a76025426982427c0b95bb0": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
- `validation-answers-matching-if-modified-since` [h1] MAY, inconclusive — [RFC9111#4.3.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.2), [RFC9110#13.1.3](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.3): step 1: request failed: Get "http://127.0.0.1:61932/t/585e310bc9df20bedf7bab5c543d24bf": context deadline exceeded (Client.Timeout exceeded while awaiting headers); step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `vary-matching-fields-are-reused` [h1] MAY, fail — [RFC9111#4.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.1): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `vary-multiple-matching-fields-are-reused` [h1] MAY, fail — [RFC9111#4.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.1), [RFC9110#12.5.5](https://www.rfc-editor.org/rfc/rfc9110#section-12.5.5): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `forwarding-adds-via` [h1] MUST, fail — [RFC9110#7.6.3](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.3): step 1: forwarded field Via is missing
- `forwarding-relays-early-hints` [h1] MUST, fail — [RFC9110#15.2](https://www.rfc-editor.org/rfc/rfc9110#section-15.2), [RFC8297](https://www.rfc-editor.org/rfc/rfc8297): step 1: 1xx responses received were [], want [103] in that order
- `forwarding-relays-trailers` [h1] MAY, fail — [RFC9110#6.5](https://www.rfc-editor.org/rfc/rfc9110#section-6.5): step 1: trailer field Mecone-Checksum is missing
- `forwarding-adds-via-to-responses` [h1] MAY, fail — [RFC9110#7.6.3](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.3): step 1: response field Via is missing
- `forwarding-max-forwards-zero-stops-here` [h1] MUST, fail — [RFC9110#7.6.2](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.2): step 1: the origin received this request 1 time(s), but the proxy must answer it itself
- `forwarding-max-forwards-is-decremented` [h1] MUST, fail — [RFC9110#7.6.2](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.2): step 1: forwarded field Max-Forwards is "5", want a match for ^[0-4]$
- `forwarding-connection-scoped-cache-control-is-dropped` [h1] MUST, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1), [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3): step 2: response field Cache-Control is "max-age=3600", but must be absent; step 2: the proxy answered without contacting the origin, but it must forward this request
- `targeted-cdn-cache-control-is-used` [h1] MAY, fail — [RFC9213#2.2](https://www.rfc-editor.org/rfc/rfc9213#section-2.2), [RFC9213#3](https://www.rfc-editor.org/rfc/rfc9213#section-3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself

### Changes from baseline

- `freshness-immutable-expires-with-freshness [h1]`: fail -> pass
- `targeted-unknown-field-changes-nothing [h1]`: inconclusive -> pass
- `validation-304-freshens-the-stored-response [h1]`: pass -> skipped
- `validation-answers-matching-if-modified-since [h1]`: fail -> inconclusive
- `validation-revalidates-stale-with-etag [h1]`: pass -> fail

## Varnish 9.1.0

- Target: http://127.0.0.1:61939
- Image: varnish:9.1.0@sha256:a1bcb3c09d4f7e8496ee42c342b8bbe8395c3631256c41e5856676a9e7f3bdff
- Client protocols: h1

- Note on `freshness-must-revalidate-when-stale`, `freshness-s-maxage-overrides-max-age`: This outcome varies from run to run, and a pass here is not a pass. Varnish answers with the stale response and revalidates in the background. The test checks only that the origin was contacted, which it sees or misses depending on whether the background request arrives first. A separate probe that checks the response itself found Varnish serving the stale response every time. Varnish's score ranged from 72 to 75 across eight runs. The test is corrected in part 2.

| Suite | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |
|---|---|---|---|---|---|---|---|
| overall | 75 | 51/67 (76.1%) | 5/8 (62.5%) | 16/26 (61.5%) | 2 | 14 | 0 |
| cache-status | 0 | - | - | 0/1 (0.0%) | 0 | 6 | 0 |
| caching | 75 | 33/43 (76.7%) | 5/7 (71.4%) | 12/19 (63.2%) | 2 | 0 | 0 |
| intermediary | 57 | 6/10 (60.0%) | 0/1 (0.0%) | 1/2 (50.0%) | 0 | 0 | 0 |
| ranges | 72 | 5/7 (71.4%) | - | 3/3 (100.0%) | 0 | 0 | 0 |
| semantics | 100 | 4/4 (100.0%) | - | - | 0 | 2 | 0 |
| targeted | 96 | 3/3 (100.0%) | - | 0/1 (0.0%) | 0 | 6 | 0 |

### Findings

- `cache-status-is-present` [h1] MAY, fail — [RFC9211#2](https://www.rfc-editor.org/rfc/rfc9211#section-2): step 1: response field Cache-Status is missing
- `directives-relayed-on-requests` [h1] MUST, fail — [RFC9111#5.2](https://www.rfc-editor.org/rfc/rfc9111#section-5.2): step 1: forwarded field Cache-Control is missing
- `directives-request-no-cache-forces-validation` [h1] MAY, fail — [RFC9111#5.2.1.4](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.4): step 2: the proxy answered without contacting the origin, but it must forward this request
- `directives-request-only-if-cached` [h1] MAY, fail — [RFC9111#5.2.1.7](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.7): step 1: status is 200, want 504; step 1: the origin received this request 1 time(s), but the proxy must answer it itself
- `freshness-must-revalidate-defeats-stale-if-error` [h1] MUST, fail — [RFC9111#4.2.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.4), [RFC9111#5.2.2.2](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.2.2), [RFC5861#4](https://www.rfc-editor.org/rfc/rfc5861#section-4): step 3: status is 200, want 503; step 3: body is "stale body", want "origin error"; step 3: the proxy answered without contacting the origin, but it must forward this request
- `freshness-s-maxage-defeats-stale-while-revalidate` [h1] MUST, fail — [RFC9111#4.2.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.4), [RFC9111#5.2.2.10](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.2.10), [RFC5861#3](https://www.rfc-editor.org/rfc/rfc5861#section-3): step 3: body is "stale body", want "updated body"
- `freshness-invalid-expires-is-already-stale` [h1] MUST, fail — [RFC9111#5.3](https://www.rfc-editor.org/rfc/rfc9111#section-5.3): step 2: the proxy answered without contacting the origin, but it must forward this request
- `freshness-request-max-age-zero-forces-reuse-check` [h1] MAY, fail — [RFC9111#5.2.1.1](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.1): step 3: the proxy answered without contacting the origin, but it must forward this request
- `freshness-request-min-fresh-is-honored` [h1] MAY, fail — [RFC9111#5.2.1.3](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.3): step 2: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-removes-every-vary-variant` [h1] MUST, inconclusive — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 4: body is "alpha before update", want "alpha after update"; step 4: the proxy answered without contacting the origin, but it must forward this request; step 5: body is "beta before update", want "beta after update"; step 5: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-unsafe-method-invalidates-target-uri` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-delete-invalidates-target-uri` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-put-invalidates-target-uri` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-unknown-method-invalidates-target-uri` [h1] MUST, inconclusive — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 2: status is 501, want 204; step 2: the proxy answered without contacting the origin, but it must forward this request; step 3: the proxy answered without contacting the origin, but it must forward this request
- `stale-if-error-window-ends` [h1] SHOULD, fail — [RFC5861#4](https://www.rfc-editor.org/rfc/rfc5861#section-4): step 3: status is 200, want 503
- `stale-if-error-does-not-cover-not-found` [h1] MUST, fail — [RFC5861#4](https://www.rfc-editor.org/rfc/rfc5861#section-4), [RFC9111#4.2.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.4): step 3: status is 200, want 404; step 3: body is "the original body", want "now missing"
- `storage-authorized-with-public` [h1] MAY, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5), [RFC9111#5.2.2.9](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.2.9): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-method-in-cache-key` [h1] MUST, fail — [RFC9111#4](https://www.rfc-editor.org/rfc/rfc9111#section-4): step 2: the proxy answered without contacting the origin, but it must forward this request
  - Note: This test is stricter than RFC 9111 section 4 requires. It fails a cache that answers a HEAD request by fetching the complete response and then reuses that response for a later GET, which the specification allows. It is left unchanged here so that this report stays comparable with Q3, and it is corrected in part 2.
- `storage-request-no-store` [h1] MAY, fail — [RFC9111#5.2.1.5](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.5): step 2: the proxy answered without contacting the origin, but it must forward this request
- `storage-authorized-with-s-maxage` [h1] MAY, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5), [RFC9111#5.2.2.10](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.2.10): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `validation-uses-a-full-validation-response` [h1] MUST, fail — [RFC9111#4.3.3](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.3): step 3: body is "the old body", want "the new body"
- `validation-if-none-match-checks-every-tag` [h1] SHOULD, fail — [RFC9110#13.1.2](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.2): step 1: status is 200, want 304; step 1: body is "listed tag", want ""
- `forwarding-relays-early-hints` [h1] MUST, fail — [RFC9110#15.2](https://www.rfc-editor.org/rfc/rfc9110#section-15.2), [RFC8297](https://www.rfc-editor.org/rfc/rfc8297): step 1: status is 503, want 200; step 1: body is "<!DOCTYPE html>\n<html>\n  <head>\n    <title>503 Backend fetch fai"... (283 bytes), want "final response"; step 1: 1xx responses received were [], want [103] in that order
- `forwarding-relays-trailers` [h1] MAY, fail — [RFC9110#6.5](https://www.rfc-editor.org/rfc/rfc9110#section-6.5): step 1: request failed: reading response body: unexpected EOF
- `forwarding-drops-proxy-connection` [h1] SHOULD, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1): step 1: forwarded field Proxy-Connection is "keep-alive", but must be absent
- `forwarding-max-forwards-zero-stops-here` [h1] MUST, fail — [RFC9110#7.6.2](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.2): step 1: the origin received this request 1 time(s), but the proxy must answer it itself
- `forwarding-max-forwards-is-decremented` [h1] MUST, fail — [RFC9110#7.6.2](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.2): step 1: forwarded field Max-Forwards is "5", want a match for ^[0-4]$
- `forwarding-connection-scoped-cache-control-is-dropped` [h1] MUST, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1), [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3): step 2: response field Cache-Control is "max-age=3600", but must be absent; step 2: the proxy answered without contacting the origin, but it must forward this request
- `request-unknown-range-unit-is-ignored` [h1] MUST, fail — [RFC9110#14.2](https://www.rfc-editor.org/rfc/rfc9110#section-14.2): step 1: status is 416, want 200; step 1: body is "", want "0123456789abcdefghij"
- `ranges-stored-if-range-mismatch-needs-full-response` [h1] MUST, fail — [RFC9110#13.1.5](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.5), [RFC9110#14.2](https://www.rfc-editor.org/rfc/rfc9110#section-14.2): step 2: the proxy answered without contacting the origin, but it must forward this request
- `targeted-cdn-cache-control-is-used` [h1] MAY, fail — [RFC9213#2.2](https://www.rfc-editor.org/rfc/rfc9213#section-2.2), [RFC9213#3](https://www.rfc-editor.org/rfc/rfc9213#section-3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself

### Changes from baseline

- `request-range-is-ignored-on-head [h1]`: fail -> pass

## Squid 7.2

- Target: http://127.0.0.1:61935
- Image: ubuntu/squid:7.2-26.04_stable@sha256:51e524f1b8c72b5ce15c288ba0b1618771cee09dc1a317b0dd7d81dc4f441312
- Client protocols: h1

> **Note:** Tested from Canonical's ubuntu/squid image, which packages Squid 7.2. The Squid project's own newest release is 7.8.

- Note on `cache-status-identifies-the-cache`: This outcome varies from run to run. Squid names itself in Cache-Status by its host name, unquoted, which is a valid identifier only when the name starts with a letter. Each run's container gets a random host name, so the test passed in 5 of 8 runs of this configuration, this one included, as it did in Q3. Squid's score was 93 when it passed and 92 when it failed.

| Suite | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |
|---|---|---|---|---|---|---|---|
| overall | 93 | 65/69 (94.2%) | 7/7 (100.0%) | 23/31 (74.2%) | 0 | 10 | 0 |
| cache-status | 75 | 1/1 (100.0%) | - | 2/6 (33.3%) | 0 | 0 | 0 |
| caching | 93 | 41/44 (93.2%) | 6/6 (100.0%) | 17/19 (89.5%) | 0 | 2 | 0 |
| intermediary | 89 | 9/10 (90.0%) | 1/1 (100.0%) | 1/2 (50.0%) | 0 | 0 | 0 |
| ranges | 100 | 7/7 (100.0%) | - | 3/3 (100.0%) | 0 | 0 | 0 |
| semantics | 100 | 4/4 (100.0%) | - | - | 0 | 2 | 0 |
| targeted | 96 | 3/3 (100.0%) | - | 0/1 (0.0%) | 0 | 6 | 0 |

### Findings

- `cache-status-reports-a-forward-reason` [h1] MAY, fail — [RFC9211#2.2](https://www.rfc-editor.org/rfc/rfc9211#section-2.2): step 1: response field Cache-Status is "ceb3db69cbf0;detail=mismatch", want a match for (?i);[ \t]*fwd[ \t]*=[ \t]*[A-Za-z*][A-Za-z0-9!#$%&'*+.^_`|~:/-]*
- `cache-status-reports-ttl-on-hit` [h1] MAY, fail — [RFC9211#2.4](https://www.rfc-editor.org/rfc/rfc9211#section-2.4): step 2: response field Cache-Status is "ceb3db69cbf0;hit;detail=match", want a match for (?i);[ \t]*ttl[ \t]*=[ \t]*-?[0-9]+
- `cache-status-reports-forwarded-status` [h1] MAY, fail — [RFC9211#2.3](https://www.rfc-editor.org/rfc/rfc9211#section-2.3): step 1: response field Cache-Status is "ceb3db69cbf0;detail=mismatch", want a match for (?i);[ \t]*fwd-status[ \t]*=[ \t]*503(?:[ \t]*[;,]|[ \t]*$)
- `cache-status-reports-storage-on-miss` [h1] MAY, fail — [RFC9211#2.5](https://www.rfc-editor.org/rfc/rfc9211#section-2.5): step 1: response field Cache-Status is "ceb3db69cbf0;detail=mismatch", want a match for (?i);[ \t]*stored(?:[ \t]*=[ \t]*\?1)?[ \t]*(?:[;,]|$)
- `directives-relayed-on-requests` [h1] MUST, fail — [RFC9111#5.2](https://www.rfc-editor.org/rfc/rfc9111#section-5.2): step 1: forwarded field Cache-Control is "max-age=259200", want a match for mecone-ext=1
- `invalidation-removes-every-vary-variant` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 5: body is "beta before update", want "beta after update"; step 5: the proxy answered without contacting the origin, but it must forward this request
- `stale-while-revalidate-serves-stale` [h1] MAY, fail — [RFC5861#3](https://www.rfc-editor.org/rfc/rfc5861#section-3): step 3: body is "the updated body", want "the original body"
- `storage-explicitly-fresh-404` [h1] MAY, fail — [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3), [RFC9111#4.2.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.2), [RFC9110#15.5.5](https://www.rfc-editor.org/rfc/rfc9110#section-15.5.5): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `validation-304-carries-the-entity-tag` [h1] MUST, fail — [RFC9110#15.4.5](https://www.rfc-editor.org/rfc/rfc9110#section-15.4.5): step 2: response field ETag is missing
- `forwarding-relays-trailers` [h1] MAY, fail — [RFC9110#6.5](https://www.rfc-editor.org/rfc/rfc9110#section-6.5): step 1: trailer field Mecone-Checksum is missing
- `forwarding-connection-scoped-cache-control-is-dropped` [h1] MUST, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1), [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3): step 2: the proxy answered without contacting the origin, but it must forward this request
- `targeted-cdn-cache-control-is-used` [h1] MAY, fail — [RFC9213#2.2](https://www.rfc-editor.org/rfc/rfc9213#section-2.2), [RFC9213#3](https://www.rfc-editor.org/rfc/rfc9213#section-3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself

### Changes from baseline

No outcomes changed.

## Apache Traffic Server 10.2.1

- Target: http://127.0.0.1:61938
- Image: trafficserver/trafficserver:10.2.1@sha256:f39a4bce59984fe97a916e99ec15ddfa8c22cdaa7c5843aeff37526ef5d24220
- Client protocols: h1

| Suite | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |
|---|---|---|---|---|---|---|---|
| overall | 87 | 58/65 (89.2%) | 5/7 (71.4%) | 17/26 (65.4%) | 2 | 17 | 0 |
| cache-status | 0 | - | - | 0/1 (0.0%) | 0 | 6 | 0 |
| caching | 88 | 38/42 (90.5%) | 4/6 (66.7%) | 14/19 (73.7%) | 2 | 2 | 0 |
| intermediary | 66 | 6/9 (66.7%) | 1/1 (100.0%) | 0/2 (0.0%) | 0 | 1 | 0 |
| ranges | 100 | 7/7 (100.0%) | - | 3/3 (100.0%) | 0 | 0 | 0 |
| semantics | 100 | 4/4 (100.0%) | - | - | 0 | 2 | 0 |
| targeted | 96 | 3/3 (100.0%) | - | 0/1 (0.0%) | 0 | 6 | 0 |

### Findings

- `cache-status-is-present` [h1] MAY, fail — [RFC9211#2](https://www.rfc-editor.org/rfc/rfc9211#section-2): step 1: response field Cache-Status is missing
- `directives-request-no-cache-forces-validation` [h1] MAY, fail — [RFC9111#5.2.1.4](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.4): step 2: the proxy answered without contacting the origin, but it must forward this request
- `freshness-request-max-age-zero-forces-reuse-check` [h1] MAY, fail — [RFC9111#5.2.1.1](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.1): step 3: the proxy answered without contacting the origin, but it must forward this request
- `freshness-duplicate-max-age-uses-the-first` [h1] SHOULD, fail — [RFC9111#4.2.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.1), [RFC9110#5.3](https://www.rfc-editor.org/rfc/rfc9110#section-5.3): step 2: the proxy answered without contacting the origin, but it must forward this request
- `freshness-duplicate-max-age-keeps-a-usable-first-value` [h1] MAY, fail — [RFC9111#4.2.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.1), [RFC9110#5.3](https://www.rfc-editor.org/rfc/rfc9110#section-5.3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `invalidation-removes-every-vary-variant` [h1] MUST, inconclusive — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 4: body is "alpha before update", want "alpha after update"; step 4: the proxy answered without contacting the origin, but it must forward this request; step 5: body is "beta before update", want "beta after update"; step 5: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-delete-invalidates-target-uri` [h1] MUST, inconclusive — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 2: status is 403, want 204; step 2: the proxy answered without contacting the origin, but it must forward this request; step 3: the proxy answered without contacting the origin, but it must forward this request
- `invalidation-unknown-method-invalidates-target-uri` [h1] MUST, fail — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 3: the proxy answered without contacting the origin, but it must forward this request
- `stale-while-revalidate-serves-stale` [h1] MAY, fail — [RFC5861#3](https://www.rfc-editor.org/rfc/rfc5861#section-3): step 3: body is "the updated body", want "the original body"
- `stale-if-error-window-ends` [h1] SHOULD, fail — [RFC5861#4](https://www.rfc-editor.org/rfc/rfc5861#section-4): step 3: status is 200, want 503
- `storage-replacement-renews-authorized-shareability` [h1] MUST, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5): step 4: the proxy answered without contacting the origin, but it must forward this request
- `storage-authorized-in-shared-cache` [h1] MUST, fail — [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3), [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5): step 2: the proxy answered without contacting the origin, but it must forward this request
- `storage-request-no-store` [h1] MAY, fail — [RFC9111#5.2.1.5](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.5): step 2: the proxy answered without contacting the origin, but it must forward this request
- `vary-repeated-lines-nominate-every-field` [h1] MUST, fail — [RFC9111#4.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.1), [RFC9110#5.3](https://www.rfc-editor.org/rfc/rfc9110#section-5.3), [RFC9110#12.5.5](https://www.rfc-editor.org/rfc/rfc9110#section-12.5.5): step 2: the proxy answered without contacting the origin, but it must forward this request
- `forwarding-relays-early-hints` [h1] MUST, fail — [RFC9110#15.2](https://www.rfc-editor.org/rfc/rfc9110#section-15.2), [RFC8297](https://www.rfc-editor.org/rfc/rfc8297): step 1: 1xx responses received were [], want [103] in that order
- `forwarding-relays-trailers` [h1] MAY, fail — [RFC9110#6.5](https://www.rfc-editor.org/rfc/rfc9110#section-6.5): step 1: trailer field Mecone-Checksum is missing
- `forwarding-via-names-the-received-protocol` [h1] MUST, fail — [RFC9110#7.6.3](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.3): step 1: forwarded field Via is "http/1.1 traffic_server[88291876-74ea-416d-816e-fb0d3a5b420e] (ApacheTrafficServer/10.2.1)", want a match for ^1\.1[ \t]+\S
- `forwarding-adds-via-to-responses` [h1] MAY, fail — [RFC9110#7.6.3](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.3): step 1: response field Via is missing
- `forwarding-connection-scoped-cache-control-is-dropped` [h1] MUST, fail — [RFC9110#7.6.1](https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1), [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3): step 2: the proxy answered without contacting the origin, but it must forward this request
- `targeted-cdn-cache-control-is-used` [h1] MAY, fail — [RFC9213#2.2](https://www.rfc-editor.org/rfc/rfc9213#section-2.2), [RFC9213#3](https://www.rfc-editor.org/rfc/rfc9213#section-3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself

### Changes from baseline

- `storage-explicitly-fresh-301 [h1]`: inconclusive -> pass

## Trickster (proxy, no cache) 2.2.2

- Target: http://127.0.0.1:61940
- Image: ghcr.io/trickstercache/trickster:2.2.2@sha256:d9bde028e98c385600bdca142c073afb567907e31246ae8c7dea65077e2b9623
- Client protocols: h1

> **Note:** The Q3 report tested the image tagged "2", which was Trickster 2.1.0 on the day it ran. This report names the release it tests.

| Suite | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |
|---|---|---|---|---|---|---|---|
| overall | 98 | 59/59 (100.0%) | 5/5 (100.0%) | 10/22 (45.5%) | 1 | 30 | 0 |
| cache-status | 100 | 1/1 (100.0%) | - | 3/3 (100.0%) | 0 | 3 | 0 |
| caching | 97 | 36/36 (100.0%) | 4/4 (100.0%) | 4/15 (26.7%) | 1 | 15 | 0 |
| intermediary | 100 | 10/10 (100.0%) | 1/1 (100.0%) | 2/2 (100.0%) | 0 | 0 | 0 |
| ranges | 100 | 7/7 (100.0%) | - | 1/1 (100.0%) | 0 | 2 | 0 |
| semantics | 100 | 4/4 (100.0%) | - | - | 0 | 2 | 0 |
| targeted | 90 | 1/1 (100.0%) | - | 0/1 (0.0%) | 0 | 8 | 0 |

### Findings

- `directives-request-only-if-cached` [h1] MAY, fail — [RFC9111#5.2.1.7](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.1.7): step 1: status is 200, want 504; step 1: the origin received this request 1 time(s), but the proxy must answer it itself
- `freshness-future-expires-is-reused` [h1] MAY, fail — [RFC9111#4.2.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.1), [RFC9111#5.3](https://www.rfc-editor.org/rfc/rfc9111#section-5.3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `invalidation-unknown-method-invalidates-target-uri` [h1] MUST, inconclusive — [RFC9111#4.4](https://www.rfc-editor.org/rfc/rfc9111#section-4.4): step 2: status is 405, want 204; step 2: the proxy answered without contacting the origin, but it must forward this request
- `stale-while-revalidate-serves-stale` [h1] MAY, fail — [RFC5861#3](https://www.rfc-editor.org/rfc/rfc5861#section-3): step 3: body is "the updated body", want "the original body"
- `stale-if-error-serves-stale` [h1] MAY, fail — [RFC5861#4](https://www.rfc-editor.org/rfc/rfc5861#section-4): step 3: status is 503, want 200; step 3: body is "the origin is unwell", want "the original body"
- `storage-reuse-fresh` [h1] MAY, fail — [RFC9111#4.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.2): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-authorized-with-public` [h1] MAY, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5), [RFC9111#5.2.2.9](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.2.9): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-authorized-with-s-maxage` [h1] MAY, fail — [RFC9111#3.5](https://www.rfc-editor.org/rfc/rfc9111#section-3.5), [RFC9111#5.2.2.10](https://www.rfc-editor.org/rfc/rfc9111#section-5.2.2.10): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-explicitly-fresh-404` [h1] MAY, fail — [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3), [RFC9111#4.2.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.2), [RFC9110#15.5.5](https://www.rfc-editor.org/rfc/rfc9110#section-15.5.5): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `storage-explicitly-fresh-301` [h1] MAY, fail — [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3), [RFC9111#4.2.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.2), [RFC9110#15.4.2](https://www.rfc-editor.org/rfc/rfc9110#section-15.4.2): step 2: the origin received this request 1 time(s), but the proxy must answer it itself
- `validation-revalidates-stale-with-etag` [h1] MAY, fail — [RFC9111#4.3.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.1): step 3: forwarded field If-None-Match is missing
- `validation-revalidates-stale-with-last-modified` [h1] MAY, fail — [RFC9111#4.3.1](https://www.rfc-editor.org/rfc/rfc9111#section-4.3.1), [RFC9110#13.1.3](https://www.rfc-editor.org/rfc/rfc9110#section-13.1.3): step 3: forwarded field If-Modified-Since is missing
- `targeted-cdn-cache-control-is-used` [h1] MAY, fail — [RFC9213#2.2](https://www.rfc-editor.org/rfc/rfc9213#section-2.2), [RFC9213#3](https://www.rfc-editor.org/rfc/rfc9213#section-3): step 2: the origin received this request 1 time(s), but the proxy must answer it itself

### Changes from baseline

No outcomes changed.

## Trickster (cache) 2.2.2

- Target: http://127.0.0.1:61937
- Image: ghcr.io/trickstercache/trickster:2.2.2@sha256:d9bde028e98c385600bdca142c073afb567907e31246ae8c7dea65077e2b9623
- Client protocols: h1

> **Note:** The Q3 report tested the image tagged "2", which was Trickster 2.1.0 on the day it ran. This report names the release it tests.

| Suite | Score | MUST | SHOULD | MAY | Inconclusive | Skipped | Errors |
|---|---|---|---|---|---|---|---|
| overall | 99 | 75/75 (100.0%) | 8/8 (100.0%) | 31/32 (96.9%) | 0 | 2 | 0 |
| cache-status | 100 | 1/1 (100.0%) | - | 6/6 (100.0%) | 0 | 0 | 0 |
| caching | 99 | 45/45 (100.0%) | 7/7 (100.0%) | 18/19 (94.7%) | 0 | 0 | 0 |
| intermediary | 100 | 10/10 (100.0%) | 1/1 (100.0%) | 2/2 (100.0%) | 0 | 0 | 0 |
| ranges | 100 | 7/7 (100.0%) | - | 3/3 (100.0%) | 0 | 0 | 0 |
| semantics | 100 | 4/4 (100.0%) | - | - | 0 | 2 | 0 |
| targeted | 100 | 8/8 (100.0%) | - | 2/2 (100.0%) | 0 | 0 | 0 |

### Findings

- `storage-explicitly-fresh-404` [h1] MAY, fail — [RFC9111#3](https://www.rfc-editor.org/rfc/rfc9111#section-3), [RFC9111#4.2.2](https://www.rfc-editor.org/rfc/rfc9111#section-4.2.2), [RFC9110#15.5.5](https://www.rfc-editor.org/rfc/rfc9110#section-15.5.5): step 2: the origin received this request 1 time(s), but the proxy must answer it itself

### Changes from baseline

No outcomes changed.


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

package suites_test

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"testing"
	"time"

	"github.com/trickstercache/mecone/pkg/client"
	"github.com/trickstercache/mecone/pkg/corpus"
	"github.com/trickstercache/mecone/pkg/origin"
	"github.com/trickstercache/mecone/pkg/proto"
	"github.com/trickstercache/mecone/pkg/results"
	"github.com/trickstercache/mecone/pkg/testdef"
	"github.com/trickstercache/mecone/suites"
)

const (
	none        = 0
	concurrency = 32
	timeout     = 5 * time.Second
)

func startOrigin(t *testing.T) *url.URL {
	t.Helper()
	ts := httptest.NewServer(origin.New(origin.Options{}).Handler())
	t.Cleanup(ts.Close)
	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func startProxy(t *testing.T, originURL *url.URL) string {
	t.Helper()
	ts := httptest.NewServer(httputil.NewSingleHostReverseProxy(originURL))
	t.Cleanup(ts.Close)
	return ts.URL
}

func runAll(t *testing.T, target, control string, tests []*testdef.Test) *results.Run {
	t.Helper()
	r, err := client.New(client.Options{Target: target, OriginControl: control, Concurrency: concurrency, Timeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	run, err := r.Run(t.Context(), tests)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func checkOutcomes(t *testing.T, run *results.Run, want map[string]results.Outcome) {
	t.Helper()
	for _, res := range run.Results {
		if res.Outcome == results.Error || res.Outcome == results.Inconclusive {
			t.Errorf("%s: %s: %v", res.ID, res.Outcome, res.Messages)
		}
		if w, ok := want[res.ID]; ok && res.Outcome != w {
			t.Errorf("%s: %s, want %s: %v", res.ID, res.Outcome, w, res.Messages)
		}
	}
}

func TestBuiltinSuitesLoad(t *testing.T) {
	c, err := corpus.Load(suites.FS)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range c.Suites() {
		if len(s.Groups) == none {
			t.Errorf("suite %s has no groups", s.ID)
		}
	}
}

// The outcomes the built-in suites produce against a bare origin, with no proxy in between.
var directOutcomes = map[string]results.Outcome{
	"cache-status-identifies-the-cache":                               results.Skipped,
	"cache-status-is-present":                                         results.Fail,
	"cache-status-reports-a-forward-reason":                           results.Skipped,
	"cache-status-reports-forwarded-status":                           results.Skipped,
	"cache-status-reports-a-hit":                                      results.Skipped,
	"cache-status-reports-storage-on-miss":                            results.Skipped,
	"cache-status-reports-ttl-on-hit":                                 results.Skipped,
	"directives-relayed-on-requests":                                  results.Pass,
	"directives-relayed-on-responses":                                 results.Pass,
	"directives-request-no-cache-forces-validation":                   results.Pass,
	"directives-request-only-if-cached":                               results.Fail,
	"forwarding-adds-via":                                             results.Fail,
	"forwarding-adds-via-to-responses":                                results.Fail,
	"forwarding-drops-connection-options":                             results.Fail,
	"forwarding-drops-fields-named-in-connection":                     results.Fail,
	"forwarding-drops-proxy-connection":                               results.Fail,
	"forwarding-keeps-repeated-field-order":                           results.Pass,
	"forwarding-max-forwards-is-decremented":                          results.Fail,
	"forwarding-max-forwards-zero-stops-here":                         results.Fail,
	"forwarding-relays-early-hints":                                   results.Pass,
	"forwarding-relays-trailers":                                      results.Pass,
	"forwarding-via-names-the-received-protocol":                      results.Skipped,
	"freshness-age-on-reuse":                                          results.Skipped,
	"freshness-must-revalidate-defeats-stale-if-error":                results.Pass,
	"freshness-s-maxage-defeats-stale-while-revalidate":               results.Pass,
	"freshness-future-expires-is-reused":                              results.Fail,
	"freshness-immutable-expires-with-freshness":                      results.Pass,
	"freshness-invalid-expires-is-already-stale":                      results.Pass,
	"freshness-max-age-overrides-expires":                             results.Pass,
	"freshness-must-revalidate-when-stale":                            results.Pass,
	"freshness-no-cache-forces-validation":                            results.Pass,
	"freshness-no-heuristic-with-explicit-expiry":                     results.Pass,
	"freshness-proxy-revalidate-when-stale":                           results.Pass,
	"freshness-request-max-age-zero-forces-reuse-check":               results.Pass,
	"freshness-request-min-fresh-is-honored":                          results.Pass,
	"freshness-s-maxage-overrides-max-age":                            results.Pass,
	"freshness-stale-response-is-revalidated":                         results.Pass,
	"freshness-unrecognized-directive-ignored":                        results.Pass,
	"freshness-upstream-age-counts":                                   results.Pass,
	"invalidation-delete-invalidates-target-uri":                      results.Pass,
	"invalidation-auth-write-removes-shared-response":                 results.Pass,
	"invalidation-removes-every-vary-variant":                         results.Pass,
	"invalidation-put-invalidates-target-uri":                         results.Pass,
	"invalidation-unknown-method-invalidates-target-uri":              results.Pass,
	"invalidation-unsafe-method-invalidates-target-uri":               results.Pass,
	"messages-204-has-no-content":                                     results.Pass,
	"messages-h1-content-is-complete":                                 results.Pass,
	"messages-h2-content-is-complete":                                 results.Skipped,
	"messages-h2-trailers-are-received":                               results.Skipped,
	"messages-head-has-no-content":                                    results.Pass,
	"messages-unknown-status-is-forwarded":                            results.Pass,
	"ranges-stored-open-ended":                                        results.Skipped,
	"ranges-stored-if-range-mismatch-needs-full-response":             results.Pass,
	"ranges-stored-suffix":                                            results.Skipped,
	"ranges-stored-unsatisfiable":                                     results.Pass,
	"request-conditional-outranks-range":                              results.Pass,
	"request-matching-if-range-gets-partial-content":                  results.Pass,
	"request-partial-content-carries-representation-fields":           results.Pass,
	"request-range-is-ignored-on-head":                                results.Pass,
	"request-stale-if-range-gets-the-whole-response":                  results.Pass,
	"request-unknown-range-unit-is-ignored":                           results.Pass,
	"stale-background-refresh-keeps-active-validator":                 results.Skipped,
	"stale-if-error-serves-stale":                                     results.Fail,
	"stale-if-error-does-not-cover-not-found":                         results.Skipped,
	"stale-if-error-window-ends":                                      results.Skipped,
	"stale-while-revalidate-serves-stale":                             results.Fail,
	"stale-while-revalidate-window-ends":                              results.Skipped,
	"storage-authorized-in-shared-cache":                              results.Pass,
	"storage-authorized-negative-response-is-not-shared":              results.Pass,
	"storage-authorized-with-s-maxage":                                results.Fail,
	"storage-authorized-with-public":                                  results.Fail,
	"storage-explicitly-fresh-301":                                    results.Fail,
	"storage-explicitly-fresh-404":                                    results.Fail,
	"storage-keeps-unrecognized-fields":                               results.Skipped,
	"storage-head-is-forwarded-as-head":                               results.Pass,
	"storage-method-in-cache-key":                                     results.Pass,
	"storage-no-store":                                                results.Pass,
	"storage-no-store-on-second-field-line":                           results.Pass,
	"storage-private-in-shared-cache":                                 results.Pass,
	"storage-request-no-store":                                        results.Pass,
	"storage-replacement-renews-authorized-shareability":              results.Pass,
	"storage-reuse-fresh":                                             results.Fail,
	"storage-target-uri-in-cache-key":                                 results.Pass,
	"storage-uncacheable-status":                                      results.Pass,
	"storage-writes-through-unsafe-methods":                           results.Pass,
	"targeted-cdn-cache-control-is-used":                              results.Fail,
	"targeted-cdn-cache-control-wins":                                 results.Skipped,
	"targeted-empty-field-falls-back":                                 results.Skipped,
	"targeted-malformed-field-falls-back":                             results.Skipped,
	"targeted-no-cache-overrides-max-age":                             results.Skipped,
	"targeted-unrecognized-directive-is-ignored":                      results.Skipped,
	"targeted-unknown-field-changes-nothing":                          results.Skipped,
	"targeted-unknown-field-is-relayed":                               results.Pass,
	"validation-304-carries-the-entity-tag":                           results.Skipped,
	"validation-304-freshens-the-stored-response":                     results.Skipped,
	"validation-answers-matching-if-modified-since":                   results.Skipped,
	"validation-answers-matching-if-none-match":                       results.Skipped,
	"validation-if-none-match-checks-every-tag":                       results.Pass,
	"validation-if-none-match-uses-weak-comparison":                   results.Pass,
	"validation-if-none-match-beats-if-modified-since":                results.Pass,
	"validation-revalidates-stale-with-last-modified":                 results.Fail,
	"validation-revalidates-stale-with-etag":                          results.Fail,
	"validation-uses-a-full-validation-response":                      results.Pass,
	"vary-absent-field-does-not-match":                                results.Pass,
	"vary-concurrent-cold-misses-remain-isolated":                     results.Pass,
	"vary-asterisk-never-matches":                                     results.Pass,
	"vary-matching-fields-are-reused":                                 results.Skipped,
	"vary-mismatched-field-is-not-reused":                             results.Pass,
	"vary-multiple-matching-fields-are-reused":                        results.Skipped,
	"vary-repeated-lines-nominate-every-field":                        results.Pass,
	"forwarding-appends-to-existing-response-via":                     results.Skipped,
	"forwarding-appends-to-existing-via":                              results.Skipped,
	"forwarding-compresses-on-request":                                results.Fail,
	"forwarding-connection-options-are-case-insensitive":              results.Fail,
	"forwarding-drops-every-listed-connection-option":                 results.Fail,
	"forwarding-drops-response-connection-options":                    results.Fail,
	"forwarding-drops-te":                                             results.Fail,
	"forwarding-drops-unlisted-keep-alive":                            results.Fail,
	"forwarding-identity-only-clients-get-identity":                   results.Pass,
	"forwarding-keeps-allow":                                          results.Pass,
	"forwarding-keeps-authentication-info":                            results.Pass,
	"forwarding-keeps-authorization":                                  results.Pass,
	"forwarding-keeps-early-data":                                     results.Pass,
	"forwarding-keeps-forwarded-elements":                             results.Pass,
	"forwarding-keeps-location":                                       results.Pass,
	"forwarding-keeps-origin-date":                                    results.Pass,
	"forwarding-keeps-priority":                                       results.Pass,
	"forwarding-keeps-repeated-response-field-order":                  results.Pass,
	"forwarding-keeps-representation-metadata":                        results.Pass,
	"forwarding-keeps-request-context-fields":                         results.Pass,
	"forwarding-keeps-set-cookie":                                     results.Pass,
	"forwarding-content-with-trailers-is-complete":                    results.Pass,
	"forwarding-keeps-trailers-out-of-headers":                        results.Pass,
	"forwarding-keeps-validators":                                     results.Pass,
	"forwarding-keeps-www-authenticate":                               results.Pass,
	"forwarding-max-forwards-on-get":                                  results.Pass,
	"forwarding-max-forwards-zero-stops-trace":                        results.Fail,
	"forwarding-no-transform-content-is-untouched":                    results.Pass,
	"forwarding-relays-repeated-early-hints":                          results.Pass,
	"forwarding-relays-unrecognized-request-fields":                   results.Pass,
	"forwarding-relays-unrecognized-response-fields":                  results.Pass,
	"forwarding-upgrade-it-does-not-perform":                          results.Fail,
	"forwarding-via-names-http-2":                                     results.Skipped,
	"gateway-does-not-retry-non-idempotent-requests":                  results.Pass,
	"gateway-error-carries-date":                                      results.Fail,
	"gateway-upstream-disconnect-is-a-gateway-error":                  results.Fail,
	"proxy-status-identifies-the-proxy":                               results.Skipped,
	"proxy-status-is-present-on-errors":                               results.Fail,
	"proxy-status-preserves-upstream-members":                         results.Pass,
	"proxy-status-reports-an-error-type":                              results.Skipped,
	"proxy-status-reports-received-status":                            results.Fail,
	"cache-status-absent-on-generated-responses":                      results.Pass,
	"cache-status-preserves-upstream-members":                         results.Pass,
	"cache-status-reports-key":                                        results.Skipped,
	"cache-status-reports-method":                                     results.Skipped,
	"cache-status-reports-request-directive":                          results.Skipped,
	"cache-status-reports-stale":                                      results.Skipped,
	"cache-status-reports-uri-miss":                                   results.Skipped,
	"cache-status-reports-vary-miss":                                  results.Skipped,
	"collapsing-conditional-waiters-receive-no-content":               results.Skipped,
	"collapsing-private-responses-are-not-shared":                     results.Pass,
	"collapsing-range-waiters-receive-the-requested-extent":           results.Skipped,
	"collapsing-uncacheable-responses-are-not-shared":                 results.Pass,
	"directives-only-if-cached-serves-stored":                         results.Skipped,
	"forwarding-connection-scoped-cache-control-is-dropped":           results.Fail,
	"forwarding-connection-scoped-via-does-not-remove-this-hop":       results.Skipped,
	"freshness-age-grows-while-stored":                                results.Skipped,
	"freshness-age-includes-upstream-age":                             results.Skipped,
	"freshness-disconnected-cache-serves-stale":                       results.Fail,
	"freshness-duplicate-max-age-keeps-a-usable-first-value":          results.Skipped,
	"freshness-duplicate-max-age-uses-the-first":                      results.Pass,
	"freshness-expires-equal-to-date-is-stale":                        results.Pass,
	"freshness-expires-is-measured-from-date":                         results.Pass,
	"freshness-heuristic-lifetime-is-short":                           results.Pass,
	"freshness-heuristic-reuse-with-last-modified":                    results.Fail,
	"freshness-must-revalidate-defeats-max-stale":                     results.Pass,
	"freshness-must-revalidate-fails-closed":                          results.Fail,
	"freshness-must-revalidate-failure-is-504":                        results.Fail,
	"freshness-negative-max-age-is-stale":                             results.Pass,
	"freshness-no-cache-defeats-stale-if-error":                       results.Pass,
	"freshness-non-integer-max-age-is-stale":                          results.Pass,
	"freshness-old-date-counts-as-age":                                results.Pass,
	"freshness-overflowing-max-age-is-fresh":                          results.Skipped,
	"freshness-past-expires-is-stale":                                 results.Pass,
	"freshness-pragma-no-cache-request":                               results.Pass,
	"freshness-proxy-revalidate-defeats-stale-if-error":               results.Pass,
	"freshness-request-max-age-limits-reuse":                          results.Pass,
	"freshness-request-max-stale-permits-stale":                       results.Fail,
	"freshness-uppercase-max-age-is-recognized":                       results.Skipped,
	"freshness-valueless-max-age-is-stale":                            results.Pass,
	"invalidation-cache-group-ignored-on-safe-methods":                results.Skipped,
	"invalidation-cache-group-is-invalidated":                         results.Pass,
	"invalidation-content-location-uri-is-invalidated":                results.Pass,
	"invalidation-failed-request-keeps-stored-response":               results.Fail,
	"invalidation-location-uri-is-invalidated":                        results.Pass,
	"invalidation-redirect-response-invalidates":                      results.Pass,
	"invalidation-safe-method-keeps-stored-response":                  results.Fail,
	"messages-204-has-no-content-length":                              results.Pass,
	"messages-205-is-forwarded":                                       results.Pass,
	"messages-304-has-no-content":                                     results.Pass,
	"messages-h2-cookie-crumbs-are-rejoined":                          results.Skipped,
	"messages-h2-omits-connection-specific-fields":                    results.Skipped,
	"messages-head-keeps-content-length":                              results.Pass,
	"messages-responses-carry-date":                                   results.Pass,
	"messages-unknown-2xx-is-forwarded":                               results.Pass,
	"messages-unknown-4xx-is-forwarded":                               results.Pass,
	"messages-unknown-method-is-forwarded":                            results.Pass,
	"ranges-stored-adjacent-range-gets-its-own-bytes":                 results.Pass,
	"ranges-stored-combines-partials":                                 results.Fail,
	"ranges-stored-different-range-is-not-confused":                   results.Pass,
	"ranges-stored-first-bytes":                                       results.Skipped,
	"ranges-stored-if-range-match":                                    results.Skipped,
	"ranges-stored-middle":                                            results.Skipped,
	"ranges-stored-partial-answers-contained-range":                   results.Fail,
	"ranges-stored-partial-is-not-served-as-complete":                 results.Pass,
	"request-if-range-date-gets-partial-content":                      results.Pass,
	"request-invalid-range-is-ignored-or-rejected":                    results.Pass,
	"request-last-byte-beyond-end-is-clamped":                         results.Pass,
	"request-multiple-ranges":                                         results.Pass,
	"request-range-is-ignored-on-post":                                results.Pass,
	"request-single-range-is-not-multipart":                           results.Pass,
	"request-suffix-longer-than-content":                              results.Pass,
	"request-unsatisfiable-range-reports-length":                      results.Pass,
	"request-weak-if-range-gets-the-whole-response":                   results.Pass,
	"stale-if-error-covers-502":                                       results.Fail,
	"stale-if-error-covers-connection-failure":                        results.Fail,
	"stale-if-error-request-directive":                                results.Fail,
	"stale-while-revalidate-refreshes-in-background":                  results.Skipped,
	"storage-428-is-never-stored":                                     results.Pass,
	"storage-429-is-never-stored":                                     results.Pass,
	"storage-431-is-never-stored":                                     results.Pass,
	"storage-511-is-never-stored":                                     results.Pass,
	"storage-authorized-with-must-revalidate":                         results.Fail,
	"storage-directive-names-are-case-insensitive":                    results.Pass,
	"storage-explicitly-fresh-204":                                    results.Fail,
	"storage-explicitly-fresh-302":                                    results.Fail,
	"storage-explicitly-fresh-308":                                    results.Fail,
	"storage-explicitly-fresh-410":                                    results.Fail,
	"storage-get-answers-head":                                        results.Skipped,
	"storage-host-in-cache-key":                                       results.Pass,
	"storage-must-understand-with-unknown-status":                     results.Pass,
	"storage-no-cache-field-is-not-reused":                            results.Pass,
	"storage-no-store-among-empty-list-members":                       results.Pass,
	"storage-post-with-content-location-serves-get":                   results.Fail,
	"storage-private-field-is-not-shared":                             results.Pass,
	"storage-private-is-case-insensitive":                             results.Pass,
	"storage-query-in-cache-key":                                      results.Pass,
	"storage-set-cookie-response-is-reused":                           results.Fail,
	"storage-unknown-method-is-not-stored":                            results.Pass,
	"targeted-decimal-max-age-is-not-consumed":                        results.Skipped,
	"targeted-expires-is-ignored":                                     results.Skipped,
	"targeted-must-revalidate-is-honored":                             results.Skipped,
	"targeted-overrides-an-uncacheable-cache-control":                 results.Skipped,
	"targeted-private-is-honored":                                     results.Skipped,
	"targeted-unknown-directive-still-overrides":                      results.Skipped,
	"validation-304-does-not-change-content-length":                   results.Skipped,
	"validation-304-updates-stored-fields":                            results.Skipped,
	"validation-conditional-on-a-miss-still-gets-304":                 results.Pass,
	"validation-head-freshens-stored-get":                             results.Fail,
	"validation-head-if-none-match":                                   results.Skipped,
	"validation-if-match-is-ignored-or-fails":                         results.Pass,
	"validation-if-match-reaches-the-origin":                          results.Pass,
	"validation-if-none-match-star":                                   results.Skipped,
	"validation-if-unmodified-since-is-ignored-or-fails":              results.Pass,
	"validation-invalid-if-modified-since-is-ignored":                 results.Pass,
	"validation-revalidates-with-weak-etag":                           results.Fail,
	"vary-absent-in-both-requests-matches":                            results.Skipped,
	"vary-asterisk-in-a-list-never-matches":                           results.Pass,
	"vary-combined-field-lines-match":                                 results.Skipped,
	"vary-field-name-case-is-ignored":                                 results.Skipped,
	"vary-keeps-separate-variants":                                    results.Skipped,
	"vary-whitespace-normalization":                                   results.Fail,
	"content-chunked-response-is-complete":                            results.Pass,
	"content-compressed-by-the-proxy-decodes-to-the-original":         results.Pass,
	"content-empty-post-keeps-its-length":                             results.Pass,
	"content-encoded-response-decodes-to-the-original":                results.Pass,
	"content-get-with-content-is-forwarded":                           results.Pass,
	"content-large-request-is-complete":                               results.Pass,
	"content-large-response-is-complete":                              results.Pass,
	"content-no-transform-encoded-response-is-untouched":              results.Pass,
	"content-post-reaches-the-origin-intact":                          results.Pass,
	"content-request-trailers-are-relayed":                            results.Pass,
	"content-request-with-trailers-is-accepted":                       results.Pass,
	"content-request-trailers-stay-out-of-the-header-section":         results.Pass,
	"content-slow-response-is-complete":                               results.Pass,
	"content-unsized-request-is-complete":                             results.Pass,
	"forwarding-keeps-repeated-request-lines-separate":                results.Pass,
	"forwarding-set-cookie-lines-are-not-combined":                    results.Pass,
	"forwarding-upstream-request-version":                             results.Pass,
	"freshness-expires-in-asctime-format-is-understood":               results.Skipped,
	"freshness-expires-in-rfc850-format-is-understood":                results.Skipped,
	"freshness-reused-response-keeps-its-date":                        results.Skipped,
	"freshness-rfc850-year-is-not-read-as-the-future":                 results.Pass,
	"gateway-oversized-response-field-is-relayed-or-refused":          results.Pass,
	"gateway-truncated-chunked-response-is-not-presented-as-complete": results.Pass,
	"gateway-truncated-response-is-not-presented-as-complete":         results.Pass,
	"invalidation-absolute-location-uri-is-invalidated":               results.Pass,
	"invalidation-other-origin-content-location-is-left-alone":        results.Skipped,
	"invalidation-other-origin-location-is-left-alone":                results.Skipped,
	"messages-204-has-no-transfer-encoding":                           results.Pass,
	"messages-8000-octet-request-line-is-supported":                   results.Pass,
	"messages-date-is-added-when-the-origin-sent-none":                results.Fail,
	"messages-h1-connection-close-is-honored":                         results.Pass,
	"messages-h1-connections-persist":                                 results.Pass,
	"messages-head-carries-the-fields-of-get":                         results.Pass,
	"messages-large-request-field-is-forwarded-or-refused":            results.Pass,
	"messages-long-target-is-forwarded-or-refused":                    results.Pass,
	"ranges-stored-multiple-ranges-carry-the-right-bytes":             results.Pass,
	"request-multiple-ranges-carry-the-right-bytes":                   results.Pass,
	"stale-while-revalidate-does-not-wait-for-the-origin":             results.Skipped,
	"storage-incomplete-chunked-response-is-not-reused-as-complete":   results.Pass,
	"storage-incomplete-response-is-not-reused-as-complete":           results.Pass,
	"storage-large-response-is-reused-whole":                          results.Skipped,
	"upstream-bare-cr-in-a-field-is-refused-or-replaced":              results.Fail,
	"upstream-chunk-extensions-are-ignored":                           results.Pass,
	"upstream-close-delimited-response-is-delivered-whole":            results.Pass,
	"upstream-differing-content-lengths-are-a-502":                    results.Fail,
	"upstream-empty-reason-phrase-is-accepted":                        results.Pass,
	"upstream-extra-data-is-not-a-second-response":                    results.Pass,
	"upstream-garbage-is-a-gateway-error":                             results.Fail,
	"upstream-http10-response-is-delivered-whole":                     results.Pass,
	"upstream-http10-version-is-not-relayed":                          results.Fail,
	"upstream-invalid-chunk-size-is-incomplete":                       results.Pass,
	"upstream-nul-in-a-field-is-refused-or-replaced":                  results.Fail,
	"upstream-repeated-content-length-is-one-length":                  results.Pass,
	"upstream-transfer-encoding-overrides-content-length":             results.Pass,
	"upstream-truncated-header-section-is-a-gateway-error":            results.Fail,
	"upstream-whitespace-before-colon-is-removed":                     results.Fail,
	"validation-if-modified-since-accepts-obsolete-date-formats":      results.Pass,
	"vary-encoded-response-is-not-served-to-identity-clients":         results.Pass,
	"vary-encoded-response-is-reused-intact":                          results.Skipped,
	"cache-status-reports-collapsed":                                  results.Skipped,
	"query-method-is-forwarded-with-its-content":                      results.Pass,
	"query-method-content-is-in-the-cache-key":                        results.Pass,
	"query-method-response-is-not-served-to-get":                      results.Pass,
	"query-method-response-is-reused":                                 results.Skipped,
	"no-vary-search-ignored-parameter-is-not-in-the-key":              results.Skipped,
	"no-vary-search-key-order-is-ignored":                             results.Skipped,
	"no-vary-search-other-parameters-stay-in-the-key":                 results.Pass,
	"no-vary-search-unparseable-field-changes-nothing":                results.Pass,
	"connections-close-option-closes-the-connection":                  results.Pass,
	"connections-expect-continue-is-answered-while-the-client-waits":  results.Pass,
	"connections-pipelined-requests-are-answered-in-order":            results.Pass,
	"connections-upgrade-is-tunneled":                                 results.Pass,
	"fields-bare-cr-is-rejected-or-replaced":                          results.Pass,
	"fields-line-without-colon-is-not-forwarded":                      results.Pass,
	"fields-nul-is-rejected-or-replaced":                              results.Pass,
	"fields-obs-fold-is-rejected-or-unfolded":                         results.Pass,
	"fields-whitespace-before-colon-is-rejected":                      results.Pass,
	"framing-both-lengths-are-read-as-chunked-or-refused":             results.Pass,
	"framing-both-lengths-close-the-connection":                       results.Fail,
	"framing-chunk-extensions-are-ignored":                            results.Pass,
	"framing-chunked-not-last-is-rejected":                            results.Pass,
	"framing-content-is-not-read-as-a-second-request":                 results.Pass,
	"framing-differing-content-lengths-are-rejected":                  results.Pass,
	"framing-non-decimal-content-length-is-rejected":                  results.Pass,
	"framing-overflowing-chunk-size-is-not-wrapped":                   results.Fail,
	"framing-repeated-content-length-is-one-length":                   results.Pass,
	"framing-signed-content-length-is-rejected":                       results.Pass,
	"framing-trailer-does-not-replace-host":                           results.Pass,
	"framing-unknown-transfer-coding-is-rejected":                     results.Pass,
	"http10-client-is-not-sent-chunked-content":                       results.Pass,
	"http10-client-is-not-sent-interim-responses":                     results.Fail,
	"http10-connection-closes-after-the-response":                     results.Pass,
	"http10-expect-continue-is-ignored":                               results.Pass,
	"http10-keep-alive-is-honored":                                    results.Pass,
	"http10-request-is-forwarded-in-the-proxys-own-version":           results.Fail,
	"http10-request-is-served":                                        results.Pass,
	"http10-request-without-host-is-served":                           results.Pass,
	"http10-simple-request-is-not-served":                             results.Pass,
	"http10-stored-response-is-not-sent-chunked":                      results.Pass,
	"http10-transfer-encoding-is-faulty-framing":                      results.Pass,
	"http10-via-names-the-received-version":                           results.Skipped,
	"messages-expect-100-continue-request-completes":                  results.Pass,
	"output-204-from-origin-with-content-is-not-relayed-with-it":      results.Fail,
	"output-304-has-nothing-after-its-header-section":                 results.Pass,
	"output-both-framings-from-origin-are-not-relayed":                results.Fail,
	"output-chunked-response-is-well-formed":                          results.Pass,
	"output-error-response-is-well-formed":                            results.Pass,
	"output-head-response-has-nothing-after-its-header-section":       results.Pass,
	"output-obs-fold-from-origin-is-not-relayed":                      results.Fail,
	"output-response-is-well-formed":                                  results.Pass,
	"output-whitespace-before-colon-from-origin-is-not-relayed":       results.Fail,
	"request-line-absolute-form-is-accepted":                          results.Pass,
	"request-line-absolute-form-outranks-host":                        results.Pass,
	"request-line-asterisk-form-options":                              results.Pass,
	"request-line-connect-is-refused":                                 results.Pass,
	"request-line-higher-minor-version-is-read-as-1-1":                results.Pass,
	"request-line-invalid-host-is-rejected":                           results.Pass,
	"request-line-leading-empty-line-is-ignored":                      results.Fail,
	"request-line-long-method-is-not-implemented":                     results.Pass,
	"request-line-missing-host-is-rejected":                           results.Pass,
	"request-line-repeated-host-is-rejected":                          results.Pass,
	"request-line-unknown-major-version-is-refused":                   results.Pass,
	"request-line-whitespace-before-the-first-field-is-not-forwarded": results.Pass,
	"storage-scheme-in-cache-key":                                     results.Skipped,
	"forwarding-via-names-http-3":                                     results.Skipped,
	"messages-h3-content-is-complete":                                 results.Skipped,
	"messages-h3-omits-connection-specific-fields":                    results.Skipped,
	"messages-h3-cookie-crumbs-are-rejoined":                          results.Skipped,
}

func proxiedOutcomes() map[string]results.Outcome {
	out := maps.Clone(directOutcomes)
	// The reference proxy strips the hop-by-hop fields it knows about; it adds no Via of its own.
	out["forwarding-drops-connection-options"] = results.Pass
	out["forwarding-drops-fields-named-in-connection"] = results.Pass
	out["forwarding-drops-proxy-connection"] = results.Pass
	out["forwarding-drops-response-connection-options"] = results.Pass
	out["forwarding-connection-options-are-case-insensitive"] = results.Pass
	out["forwarding-drops-every-listed-connection-option"] = results.Pass
	out["forwarding-drops-te"] = results.Pass
	out["forwarding-drops-unlisted-keep-alive"] = results.Pass
	// It answers 502 when the origin drops the connection, with a Date and no Proxy-Status.
	out["gateway-upstream-disconnect-is-a-gateway-error"] = results.Pass
	out["gateway-error-carries-date"] = results.Pass
	out["freshness-must-revalidate-fails-closed"] = results.Pass
	out["forwarding-connection-scoped-cache-control-is-dropped"] = results.Pass
	// It adds a Date the origin left out, speaks HTTP/1.1 to its client whatever the origin spoke,
	// and answers 502 to an origin message it cannot parse; it does not relay request trailers.
	out["content-request-trailers-are-relayed"] = results.Fail
	out["messages-date-is-added-when-the-origin-sent-none"] = results.Pass
	out["upstream-bare-cr-in-a-field-is-refused-or-replaced"] = results.Pass
	out["upstream-differing-content-lengths-are-a-502"] = results.Pass
	out["upstream-garbage-is-a-gateway-error"] = results.Pass
	out["upstream-http10-version-is-not-relayed"] = results.Pass
	out["upstream-nul-in-a-field-is-refused-or-replaced"] = results.Pass
	out["upstream-truncated-header-section-is-a-gateway-error"] = results.Pass
	// Read strictly, what it writes is well formed: it drops an origin field line it cannot
	// write correctly and refuses a response framed two ways. It relays a 100 to an HTTP/1.0 client.
	out["framing-overflowing-chunk-size-is-not-wrapped"] = results.Pass
	out["http10-expect-continue-is-ignored"] = results.Fail
	out["http10-request-is-forwarded-in-the-proxys-own-version"] = results.Pass
	out["output-204-from-origin-with-content-is-not-relayed-with-it"] = results.Pass
	out["output-both-framings-from-origin-are-not-relayed"] = results.Pass
	out["output-obs-fold-from-origin-is-not-relayed"] = results.Pass
	out["output-whitespace-before-colon-from-origin-is-not-relayed"] = results.Pass
	return out
}

func TestBuiltinSuitesAgainstReferences(t *testing.T) {
	// Pins the outcomes the built-in suites must produce with no proxy at all, and through a
	// non-caching httputil.ReverseProxy.
	c, err := corpus.Load(suites.FS)
	if err != nil {
		t.Fatal(err)
	}
	originURL := startOrigin(t)

	cases := map[string]struct {
		target string
		want   map[string]results.Outcome
	}{
		"direct":       {originURL.String(), directOutcomes},
		"reverseproxy": {startProxy(t, originURL), proxiedOutcomes()},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkOutcomes(t, runAll(t, tc.target, originURL.String(), c.Tests()), tc.want)
		})
	}
}

// The framed tests the origin's own HTTP/2 server does not pass: it answers before it has read a
// request's content, serves a request whose host and :authority disagree, and ends a connection
// that spreads a header block over a thousand frames.
var http2Failures = map[string]bool{
	"framed-messages-content-length-mismatch-is-rejected":         true,
	"framed-messages-host-that-contradicts-authority-is-rejected": true,
	"h2-framing-continuation-flood-is-tolerated":                  true,
}

func suiteTests(c *corpus.Corpus, suite string) []*testdef.Test {
	var tests []*testdef.Test
	for _, tt := range c.Tests() {
		if tt.Suite == suite {
			tests = append(tests, tt)
		}
	}
	return tests
}

// startH2COrigin starts an origin that speaks HTTP/2 without TLS as well as HTTP/1.1.
func startH2COrigin(t *testing.T) string {
	t.Helper()
	ts := httptest.NewUnstartedServer(origin.New(origin.Options{}).Handler())
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	ts.Config.Protocols = protocols
	ts.Start()
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestFramedSuiteAgainstTheOrigin(t *testing.T) {
	c, err := corpus.Load(suites.FS)
	if err != nil {
		t.Fatal(err)
	}
	tests := suiteTests(c, "framed")
	r, err := client.New(client.Options{Target: startH2COrigin(t), Protocols: []proto.Proto{proto.H2C}, Concurrency: concurrency, Timeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	run, err := r.Run(t.Context(), tests)
	if err != nil || len(run.Results) != len(tests) || len(tests) == none {
		t.Fatalf("%d results for %d tests: %v", len(run.Results), len(tests), err)
	}
	want := make(map[string]results.Outcome, len(tests))
	for _, tt := range tests {
		want[tt.ID] = results.Pass
		if http2Failures[tt.ID] {
			want[tt.ID] = results.Fail
		}
	}
	checkOutcomes(t, run, want)
}

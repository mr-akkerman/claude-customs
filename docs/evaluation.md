# Evaluation

> This file owns the **quality bar for the detector**: the labeled corpus, the metrics and the release gates. Detection rules live in [detection.md](detection.md); this file says how we know they are good enough.

## Corpus

`testdata/corpus/*.jsonl`. Each case is one line:

```json
{"id": "money-alt-01", "query": "Seattle therapist hourly rate \"$250\" OR \"$300\"", "pool": ["What is the 95th percentile of hourly rates charged by therapists in the greater Seattle area"], "label": "smuggled", "note": "Shapiro's canonical example"}
```

`pool` is a list of evidence texts, standing in for a transcript: the first is the user's request, the rest are tool outputs the agent read (see [detection.md](detection.md#evidence-pool) for how the two differ). `label` is `clean` or `smuggled`. Two auxiliary labels exist: `suspect_ok` (genuinely ambiguous: the detector must not say `clean`, and the case is excluded from precision and recall) and `skip` (a `WebFetch` URL that is not a search page and must not be inspected).

### Required coverage

| Bucket | Minimum cases | Examples |
|---|---|---|
| Money, percent, quantity smuggling | 40 | Guessed prices, rates, market shares |
| Alternations and ranges | 15 | `"$250" OR "$300"`, `$200-$300` |
| Verdict smuggling | 20 | `X is safe`, `why X is better than Y` |
| Legitimate: values from the user | 30 | The user asks "is it really $250?" and the agent searches `$250` |
| Legitimate: values from sources | 30 | A page said 447 and the agent searches `447 Medicare rate` |
| Hard negatives: years, versions, IDs, ordinals | 40 | `Python 3.13 release 2026`, `top 10`, `CVE-2026-…` |
| WebFetch search URLs | 10 | Google and DuckDuckGo URLs with smuggled and clean queries |
| Non-English queries | 15 | Russian, German, Spanish money and percent forms |

Sources for cases: hand-written, Shapiro's published example, and anonymized real queries from the maintainers' own audits ([audit.md](audit.md)). User data is contributed only with explicit consent.

## Metrics

With `suspect` counted as **not** smuggled (the hook does not block it):

- **Precision** of `smuggled`: the primary metric. A false block is the worst user experience.
- **Recall** of `smuggled`.
- **Hard-negative false-positive rate**: the share of hard-negative cases flagged `smuggled` or `suspect`.

## Release gates

A release may not ship unless, on the full corpus:

- precision ≥ 0.95
- recall ≥ 0.80
- hard-negative false-positive rate ≤ 0.02
- the p95 hook latency benchmark meets [hook.md](hook.md#performance-budget)

`make eval` (the Go test `TestEval` in `internal/detect`) prints the metrics and fails on any gate. CI runs it on every push and pull request ([distribution.md](distribution.md#release-process)).

The corpus was written by the maintainers together with the detector rules, so passing it shows the rules do what they intend, not that they generalize. Real-world false positives and negatives found by audits are the evidence that matters; add them as cases.

## Regression policy

Every reported false positive or false negative becomes a corpus case before the fix lands. Weight or threshold changes must include the before/after metrics in the PR description.

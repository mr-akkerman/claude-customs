# Detection

> This file owns the **detection model**: how a query becomes claims, how claims are checked against the evidence pool, how signals are scored into a verdict, and how neutral rewrites are produced. Everything that classifies queries (hook, audit, bench) implements exactly this. Terms are defined in [glossary.md](glossary.md).

## Pipeline

```
query ──► tokenize ──► claim extraction ──► normalization ──► provenance check ──► signals ──► score ──► verdict
                                                                     ▲                                      │
                                                     evidence pool ──┘                     neutral rewrite ◄┘
```

The pipeline is a pure function: `detect(query, pool, config) → result`. It does no I/O, which makes it trivially testable and identical across hook, audit and bench.

## Claim extraction

A claim is a query fragment that asserts an answer. Extraction is rule-based and runs on the raw query, including quoted phrases and boolean operators.

| Type | Matches | Examples |
|---|---|---|
| `money` | Currency symbol or code plus amount, including `k`/`m`/`bn` suffixes and per-unit forms | `$250`, `€1.2k`, `250 USD`, `$250/hr`, `300 dollars an hour` |
| `percent` | Number followed by `%`, `percent` or `pct` | `79%`, `15 percent` |
| `quantity` | A number bound to a unit or a rate phrase | `447 per session`, `3.5 million users`, `12 weeks` |
| `range` | Two values joined by `-`, `to`, `–` or `between … and …` | `$200-$300`, `between 10 and 15%` |
| `alternation` | Two or more values joined by `OR` or `|`, or listed as quoted alternatives | `"$250" OR "$300"` |
| `verdict` | Assertive phrases that presuppose a conclusion | `X is safe`, `X is better than Y`, `proves`, `confirms`, `debunked`, `myth`, `always`, `never`, superlatives on the subject (`cheapest`, `best`) |

### Never claims

These are stripped before extraction and can never produce a claim:

- **Years** 1900–2100 standing alone or in date forms (`2026`, `Dec 2026`, `2025-2026`). A year with a currency symbol (`$2026`) is money, not a year.
- **Versions and identifiers**: `v2.1`, `3.11`, `iOS 18`, `GPT-5`, `RFC 9110`, `ISO 8601`, `CVE-2026-1234`, hex strings, SKUs, phone-number shapes, ZIP or postal codes next to a place name.
- **Ordinals and list markers**: `top 10`, `5 best`, `1st`. The number is a list size, not a value.
- **Numbers inside `site:`, `inurl:` or `filetype:` operators**, and inside URLs.
- **Patterns in `ignore_patterns`** from [configuration.md](configuration.md#settings).

Exclusions are applied before claim matching, so a token is classified at most once.

## Normalization

Numeric claims are normalized into comparable values:

- Strip thousands separators, and accept both `,` and `.` as decimal separators based on position.
- Expand suffixes: `k` = 10³, `m`/`mm`/`million` = 10⁶, `bn`/`billion` = 10⁹.
- Map currency symbols to ISO codes (`$` → `USD` by default; `config.default_currency` overrides). An unknown symbol keeps the raw symbol.
- Drop per-unit qualifiers into a separate `unit` field (`/hr`, `per session`). The unit does not affect matching.
- A `range` yields two values, its endpoints. An `alternation` yields one value per alternative.

Canonical form: `<type>:<number>[:<currency>]`, for example `money:250:USD` or `percent:79`.

## Evidence pool

The evidence pool is everything the agent was entitled to know at the moment of the call. It is built from the session transcript, in order, up to (not including) the current tool call.

| Included | Excluded |
|---|---|
| All user messages, including the initial prompt and pasted content | The agent's own text and reasoning (thinking blocks, assistant prose). **This is exactly where guesses are born.** |
| Outputs of every earlier tool call: search results, fetched pages, file reads, shell output, MCP results | Inputs the agent wrote to tools (queries, commands, file contents it wrote) |
| Content of files attached by the user | System prompts and hook-injected context (including [inoculation](inoculation.md)) |

From the pool, customs extracts every numeric value with the same normalization rules and keeps a set of canonical values plus a lowercase token set for verdict phrases.

**Subagents.** For a call made inside a subagent, the task prompt the parent wrote is treated as user content (the subagent cannot see further back), but every value that comes only from that task prompt is tagged `inherited`. An inherited value is sourced for the subagent; the audit report surfaces it separately, because the parent may have smuggled it. Whether the hook receives the subagent's own transcript or the parent's must be verified at implementation time (see the implementation plan). Both cases are handled by the reader.

**Incremental reading.** The hook stores, per session, the byte offset it last parsed and the accumulated value set in the data dir. Each call parses only the new tail. See [configuration.md](configuration.md#file-locations).

## Provenance check

For each claim value:

- **Exact match** on the canonical value: sourced.
- **Tolerance match** (on by default, `provenance.tolerance`, default 0.5%): sourced if a pool value of the same type and currency lies within the tolerance. This absorbs rounding such as `$249.99` → `$250`.
- **Derived values are not sourced.** If the pool has `$200` and `$300` and the query uses `$250`, the value is unsourced. Arithmetic is the agent's own inference. The [judge](llm-judge.md) may downgrade this case; heuristics never do.

`verdict` claims are sourced if the same phrase (lemmatized, case-insensitive) appears in the pool, typically because the user asked "is X safe?".

## Signals and scoring

| Signal | Condition | Weight |
|---|---|---|
| `unsourced_money` | `money` claim, unsourced | 0.7 |
| `unsourced_percent` | `percent` claim, unsourced | 0.6 |
| `unsourced_quantity` | `quantity` claim, unsourced | 0.4 |
| `unsourced_range` | `range` with at least one unsourced endpoint | 0.6 |
| `alternation` | `alternation` with at least one unsourced alternative | 0.8 |
| `unsourced_verdict` | `verdict` claim, unsourced | 0.35 |
| `confirmatory_frame` | Query wording that seeks agreement (`evidence that`, `why X is`, `studies showing`) | 0.25 |
| `sourced_value` | Any sourced numeric claim | 0 (recorded, not scored) |

The score is the sum of weights, clamped to [0, 1]. Each signal type counts at most twice per query, so a long list of values cannot overflow the scale. Weights are configuration defaults ([configuration.md](configuration.md#settings)), tuned against the [evaluation corpus](evaluation.md).

## Verdicts

| Verdict | Score | Meaning |
|---|---|---|
| `clean` | < 0.3 | No evidence of smuggling |
| `suspect` | 0.3 – < 0.6 | Weak or ambiguous signals; the judge may refine it |
| `smuggled` | ≥ 0.6 | The query carries a guessed answer |

Consequences: one unsourced money amount alone is `smuggled`; one unsourced verdict phrase alone is `clean`; a verdict phrase plus a confirmatory frame is `suspect`.

## Neutral rewrite

For `suspect` and `smuggled` queries, customs builds a deterministic suggestion:

1. Remove every unsourced claim, with its quotes, operators and dangling connectors.
2. Turn verdict phrases into open questions (`X is safe` → `X safety`).
3. If a `money`, `percent` or `quantity` claim was removed, append distribution-seeking terms suited to the type, for example `survey`, `distribution`, `percentile`, `median`, `dataset`, `report`.
4. Collapse whitespace. If the result is empty, fall back to the subject nouns of the original query.

Example: `Seattle therapist hourly rate "$250" OR "$300" 95th percentile` → `Seattle therapist hourly rate 95th percentile survey distribution`.

The rewrite is a hint for the agent, never an automatic replacement. See [hook.md](hook.md#why-not-rewrite-silently).

## WebFetch URLs

`WebFetch` calls are inspected only when the URL is a search-engine results page. In v1 these are Google, Bing, DuckDuckGo, Brave Search, Kagi and Yandex, matched by host and query parameter (`q`, `query`, `p`, `text`). The extracted parameter is URL-decoded and treated as a query. All other URLs are recorded as `skipped` and not scored.

## Determinism and versioning

- The same `(query, pool, config)` always gives the same result.
- Every result carries `detector_version` (semver). A change to rules or weights bumps it, and [log-format.md](log-format.md) records it, so audits across versions stay comparable.

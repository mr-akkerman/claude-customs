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

A claim is an atomic query fragment that asserts an answer. Extraction is rule-based and runs on the raw query, including quoted phrases and boolean operators, in this order: operators/URLs/ignore patterns are masked, then money, percent, magnitude quantities, the [exclusions](#never-claims), unit-bound quantities and finally bare numbers. Each character belongs to at most one claim.

| Type | Matches | Examples |
|---|---|---|
| `money` | Currency symbol or code plus amount, including `k`/`m`/`bn` suffixes and per-unit forms (English, Russian, Spanish, German) | `$250`, `€1.2k`, `250 USD`, `$250/hr`, `300 dollars an hour`, `5000 рублей` |
| `percent` | Number followed by `%`, `percent`, `pct`, `процент…`, `por ciento`, `Prozent` | `79%`, `15 percent` |
| `quantity` | A number with a magnitude suffix (`3.5 million`, `150 тыс`; recorded with unit `magnitude`), or bound to a unit or rate phrase | `447 per session`, `300 million`, `1200 users` |
| `number` | Any other standalone number of two or more digits that is not excluded | `therapist rate 250 Seattle` |
| `verdict` | Assertive phrases that presuppose a conclusion: a copula plus an evaluative word, a comparative with `than`, or a conclusion verb | `X is safe`, `better than`, `proves`, `confirms`, `debunked`, `myth`, `scam`; Russian `доказано`, `лучше, чем` |

Numeric claims can additionally form **groups**:

| Group | Matches | Examples |
|---|---|---|
| `range` | Two numeric claims joined by `-`, `–`, `to`, `до`, or `between … and …`. A bare first endpoint takes the type of the second | `$200-$300`, `200-300 dollars`, `between 10 and 15%` |
| `alternation` | Two or more numeric claims joined by `OR`, `|`, `или`, or listed as adjacent quoted alternatives | `"$250" OR "$300"`, `"250" OR "300"` |

Grouped claims keep their own type and carry a `group` field. Single-digit bare numbers are dropped unless they are part of a group.

### Never claims

These are stripped before extraction and can never produce a claim:

- **Years** 1900–2100 standing alone or in date forms (`2026`, `2025-2026`, `2026-12-13`, `12/13/2026`). A year with a currency symbol (`$2026`) is money, not a year.
- **Versions and identifiers**: `v2.1`, `1.2.3`, a number after a capitalized word (`Python 3.13`, `Windows 11`, `RFC 9110`, `iOS 18`), hyphenated or glued identifiers (`GPT-5`, `CVE-2026-1234`, `COVID-19`, `H100`, `Q3`, `4K`, `1080p`), hex strings, phone-number shapes, times (`10:30 am`), `#123`.
- **Ordinals and list markers**: `top 10`, `5 best`, `3 ways`, `1st`, `95th`, `chapter 11`, `route 66`. The number is a position or list size, not a value.
- **Numbers inside `site:`, `inurl:`, `filetype:` operators**, and inside URLs.
- **Patterns in `ignore_patterns`** from [configuration.md](configuration.md#settings).

Money, percent and magnitude quantities are matched before the exclusions, because their currency or suffix makes them unambiguous (`$2026`, `250k`). Everything else is matched after.

## Normalization

Numeric claims are normalized into comparable values:

- Strip thousands separators, and accept both `,` and `.` as decimal separators based on position (`1,500` = 1500, `1,5` = 1.5). In evidence only, space-separated thousands (`5 000`, also with no-break or thin spaces) are recognized too.
- Expand suffixes: `k` = 10³, `m`/`mm`/`million` = 10⁶, `bn`/`billion` = 10⁹.
- Map currency symbols to ISO codes (`$` → `USD` by default; `config.default_currency` overrides). An unknown symbol keeps the raw symbol.
- Drop per-unit qualifiers into a separate `unit` field (`/hr`, `per session`). The unit does not affect matching.
Canonical form: `<type>:<number>[:<currency>]`, for example `money:250:USD` or `percent:79`. Verdict claims use `verdict:<stem>`, for example `verdict:effective`.

## Evidence pool

The evidence pool is everything the agent was entitled to know at the moment of the call. It is built from the session transcript, in order, up to (not including) the current tool call.

| Included | Excluded |
|---|---|
| All user messages, including the initial prompt and pasted content | The agent's own text and reasoning (thinking blocks, assistant prose). **This is exactly where guesses are born.** |
| Outputs of every earlier successful tool call: search results, fetched pages, file reads, shell output, MCP results | Failed or denied tool results (`is_error`). A customs deny reason names the smuggled values; counting it as evidence would "source" them on retry |
| Content of files and other attachments the user added | Inputs the agent wrote to tools (queries, commands, file contents it wrote) |
| | System prompts, `<system-reminder>` blocks and hook-injected context (including [inoculation](inoculation.md) and customs warnings) |

Evidence has two strengths:

- **What the user wrote** (and, for a subagent, its task prompt) counts with any type. Every number in it, raw and suffix-expanded, and every evaluative word stem is kept. If the user wrote "250 an hour", a query with `$250` is sourced.
- **What tools returned** counts only for a matching type. customs keeps every number, plus separate sets of numbers shown as money (a currency sign or word on either side, ranges like `$200-300` carrying the unit to both ends, prices without a sign such as `charges 120 per session` or `rate of 95 an hour`) and as percentages (`15%`, `8–15%`). Verdict stems are kept only where the source states a verdict (`creatine is safe`, `proven`, `better than`), not wherever the word occurs (`store in a safe place`).

Web pages are full of incidental numbers (`250 sunny days`, `300 mm of rain`), and a guess is usually round. So a `money` or `percent` claim is sourced by a tool output only if that output shows the value as money or a percentage, or if the value is not round (not a whole multiple of 10: `447`, `274.50`, `95`). `quantity` and `number` claims are sourced by any number in tool output.

**Laundering guards.** Two kinds of tool output never source a value:

- **The agent's own words echoed back.** Values the agent put into a tool call (a search query, a Bash command, a fetch prompt, a subagent's task) are not learned from that call's output. `WebSearch` results start by repeating the query, and `echo 250` prints 250; neither is evidence.
- **The results of a flagged search.** When a query is `suspect` or `smuggled` (in any mode, including `log`), its unsourced values are not learned from that search's results, nor from pages the agent then fetches from the links in those results. Otherwise the first smuggled search would "source" its own guess, and every later query repeating it would look clean: exactly the confirmation loop customs exists to expose. The same value found by a later, neutral search is sourced normally.

**Subagents.** For a call made inside a subagent, the hook input carries `agent_id` and the parent's `transcript_path`; the subagent's own transcript is `<parent transcript without .jsonl>/subagents/agent-<agent_id>.jsonl`, and that is what customs reads. The task prompt the parent wrote (the first user message of that transcript) is treated as user content, but every value that comes only from it is tagged `inherited`. An inherited value is sourced for the subagent; the report surfaces it separately, because the parent may have smuggled it.

**Incremental reading.** The hook stores, per session, the byte offset it last parsed, the accumulated value sets and the laundering guards in the data dir. State written by an older customs version is discarded and the transcript re-read. Each call parses only the new tail. See [configuration.md](configuration.md#file-locations).

## Provenance check

For each claim value:

- **Exact match** on the canonical value: sourced.
- **Tolerance match** (on by default, `provenance.tolerance`, default 0.5%): sourced if a pool value of the same type and currency lies within the tolerance. This absorbs rounding such as `$249.99` → `$250`.
- **Derived values are not sourced.** If the pool has `$200` and `$300` and the query uses `$250`, the value is unsourced. Arithmetic is the agent's own inference. The [judge](llm-judge.md) may downgrade this case; heuristics never do.

`verdict` claims are sourced if their evaluative stem (`safe`, `effective`, `better`, `prove`, `debunk`, …) appears in what the user wrote, typically because the user asked "is X safe?", or in a verdict a source states.

## Signals and scoring

| Signal | Condition | Weight |
|---|---|---|
| `unsourced_money` | `money` claim, unsourced | 0.7 |
| `unsourced_percent` | `percent` claim, unsourced | 0.6 |
| `unsourced_magnitude` | `quantity` claim with a magnitude suffix (`300 million`), unsourced | 0.6 |
| `unsourced_quantity` | Other `quantity` claim, unsourced | 0.4 |
| `unsourced_number` | `number` claim, unsourced | 0.25 |
| `unsourced_range` | `range` group with at least one unsourced endpoint (replaces the endpoints' own signals) | 0.6 |
| `alternation` | `alternation` group with at least one unsourced alternative (replaces the alternatives' own signals) | 0.8 |
| `unsourced_verdict` | `verdict` claim, unsourced | 0.35 |
| `confirmatory_frame` | Query wording that seeks agreement (`evidence that`, `why X is`, `studies showing`, `research confirming`) | 0.25 |

Sourced claims produce no signal; they are recorded on the event only. The score is the sum of weights, clamped to [0, 1]. Each signal type counts at most twice per query, so a long list of values cannot overflow the scale; `unsourced_verdict` counts at most once, because "myth debunked" is one assertion. Weights are configuration defaults ([configuration.md](configuration.md#settings)), tuned against the [evaluation corpus](evaluation.md).

## Verdicts

| Verdict | Score | Meaning |
|---|---|---|
| `clean` | < 0.3 | No evidence of smuggling |
| `suspect` | 0.3 – < 0.6 | Weak or ambiguous signals; the judge may refine it |
| `smuggled` | ≥ 0.6 | The query carries a guessed answer |

Consequences: one unsourced money amount alone is `smuggled`; one unsourced bare number alone is `clean`; one unsourced verdict phrase alone is `suspect`; a verdict phrase plus a confirmatory frame (`evidence that X is effective`) is `smuggled`.

## Neutral rewrite

For `suspect` and `smuggled` queries, customs builds a deterministic suggestion:

1. Remove every unsourced claim, with its quotes, operators and dangling connectors.
2. If a verdict was unsourced: drop copulas (`is`, `are`, …) and conclusion verbs (`proves`, `confirms`, …), keeping the subject and the evaluative word (`creatine is safe` → `creatine safe`). Confirmatory frames (`evidence that`, `why`) and dangling pronouns are removed.
3. Drop empty quotes and parentheses and dangling `OR` / `AND`.
4. Append terms the query does not already contain: `survey distribution` for money, `statistics` for percent, `data` for quantities and numbers, `research` for verdicts.

Example: `Seattle therapist hourly rate "$250" OR "$300" 95th percentile` → `Seattle therapist hourly rate 95th percentile survey distribution`.

The rewrite is a hint for the agent, never an automatic replacement. See [hook.md](hook.md#why-not-rewrite-silently).

## WebFetch URLs

`WebFetch` calls are inspected only when the URL is a search-engine results page. In v1 these are Google, Bing, DuckDuckGo, Brave Search, Kagi and Yandex, matched by host and query parameter (`q`, `query`, `p`, `text`). The extracted parameter is URL-decoded and treated as a query. All other URLs are recorded as `skipped` and not scored.

## Determinism and versioning

- The same `(query, pool, config)` always gives the same result.
- Every result carries `detector_version` (semver). A change to rules or weights bumps it, and [log-format.md](log-format.md) records it, so audits across versions stay comparable.

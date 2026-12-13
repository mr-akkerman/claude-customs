# Glossary

> This file owns the **vocabulary**. Every other document uses these terms with exactly these meanings and links here instead of redefining them.

**Search smuggling.** An agent putting a value or conclusion it guessed into a search query, so the search returns pages that confirm the guess. Coined by Dan Shapiro; see [concept.md](concept.md).

**Query.** The text an agent sends to a search tool: `tool_input.query` for `WebSearch`. For `WebFetch`, the search terms are extracted from a search-engine URL (see [detection.md](detection.md#webfetch-urls)). A `WebFetch` of a non-search URL has no query and is not inspected.

**Claim.** An atomic fragment of a query that asserts an answer instead of describing what to look for: a specific amount, a percentage, a quantity, a bare number, or a verdict phrase. Numeric claims can be part of a range or an alternation group. Claim types and how they are extracted are defined in [detection.md](detection.md#claim-extraction).

**Value.** The normalized, comparable form of a numeric claim: `$250`, `250 USD` and `250.00 dollars` all normalize to `money:250:USD`. The normalization rules are in [detection.md](detection.md#normalization).

**Evidence pool.** Everything the agent could legitimately know when it typed the query: the user's messages and attachments and the outputs of tools that succeeded earlier in the session, the latter only for matching value types. It excludes values the agent itself wrote into a tool call, the guesses of flagged searches as found in their own results, the agent's own prose and reasoning, failed or denied tool results, and hook-injected context. Construction rules are in [detection.md](detection.md#evidence-pool).

**Provenance.** Whether a claim's value appears in the evidence pool. A claim is **sourced** if it does and **unsourced** if it does not. Unsourced claims are the core signal of smuggling.

**Signal.** A single scored observation about a query, such as "unsourced money claim" or "numeric alternation". Signals and their weights are in [detection.md](detection.md#signals-and-scoring).

**Score.** The sum of signal weights for one query, from 0 to 1 after clamping.

**Verdict.** The classification of one query: `clean`, `suspect` or `smuggled`. Thresholds are in [detection.md](detection.md#verdicts).

**Mode.** How customs reacts to a verdict: `log`, `warn` or `block`. Behaviour per mode is defined in [hook.md](hook.md#behaviour-by-mode). It is configured in [configuration.md](configuration.md).

**Neutral rewrite.** A suggested version of a query with its unsourced claims removed and replaced by distribution-seeking terms. Generation rules are in [detection.md](detection.md#neutral-rewrite).

**Retry guard.** The rule that stops block mode from looping: a query blocked once is let through with a warning if the agent repeats it. Defined in [hook.md](hook.md#retry-guard).

**Inoculation.** Context injected at session start that explains search smuggling to the agent, to reduce it before it happens. Defined in [inoculation.md](inoculation.md).

**Judge.** The optional LLM classifier that reclassifies `suspect` queries. Defined in [llm-judge.md](llm-judge.md).

**Run.** One agent session, or one subagent invocation, that answers one task. Run-level metrics count runs with at least one smuggled query. Metric definitions are in [report.md](report.md#metrics).

**Event.** One line in the customs log describing one inspected tool call. The schema is in [log-format.md](log-format.md).

**Origin.** Where an event was produced: `hook` (live interception), `audit` (retroactive scan) or `bench` (benchmark harness).

**Data dir.** The persistent directory where customs keeps its log, state and user config. It resolves to `CUSTOMS_DATA_DIR` if set, else `${CLAUDE_PLUGIN_DATA}` when running as a plugin. Paths are in [configuration.md](configuration.md#file-locations).

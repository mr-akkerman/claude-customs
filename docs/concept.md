# Concept

> This file owns the **why** of customs: the problem, the thesis, the goals and the non-goals. How things work lives in the component files linked from [architecture.md](architecture.md). Terms in *italics* are defined in [glossary.md](glossary.md).

## The problem

Research agents do not search neutrally. Asked a question that needs data ("what is the 95th percentile hourly rate of therapists in Seattle?"), an agent often forms a guess first and then types that guess into the search box: `therapist hourly rate "$250" OR "$300" Seattle`. The search engine obediently returns pages that contain those numbers, the agent reads them as confirmation, and the final answer comes out confidently cited and systematically wrong.

Dan Shapiro named this **search smuggling** and measured it ([Search smuggling, Dec 8 2026](https://www.danshapiro.com/blog/2026/12/search-smuggling/)):

- 1,075 runs, 13,248 searches, 11 models across Codex, Claude Code and Google Antigravity.
- The share of runs with at least one smuggled query grew with reasoning effort: 32% at Low, 42% at Medium, 65% at High, 79% at XHigh.
- The share of *individual* searches that smuggle stayed flat (13–15%). Higher effort simply searches more, so more runs get contaminated.
- The averaged answer ($274) landed far below the reference value ($447). The estimates were biased low, toward the guesses.

The key observation: **checking citations does not catch this.** Every cited page is real and really says what the agent claims. The bias sits one step earlier, in what the agent chose to look for. The only place the defect is visible is the raw query.

## Why existing approaches miss it

| Approach | What it checks | Why it misses smuggling |
|---|---|---|
| Citation / answer audits (e.g. [DeepTRACE](https://arxiv.org/html/2509.04499v1)) | Whether the answer is supported by the cited sources | The sources *do* support the answer; they were selected to |
| Search-agent red-teaming (e.g. [SafeSearch](https://arxiv.org/html/2509.23694v4)) | Robustness to unsafe or adversarial results | The failure is self-inflicted, not adversarial |
| Prompt inoculation (Shapiro's "read this first" line) | Nothing; it changes behaviour | Works in his tests (42/131 → 0/190 smuggled queries), but gives no measurement, no evidence, no per-query visibility |

Nobody inspects the queries themselves, continuously, where the agent actually runs.

## Thesis

A smuggled value is one that **entered the query from the model's own head**: it is not in what the user asked and not in anything the agent has already read. That makes smuggling detectable without guessing intent. We check *where the value came from* (*provenance*), not merely whether a number is present. The check is deterministic, local, free and fast enough to run on every search.

## What customs is

customs is a Claude Code plugin that acts as a customs checkpoint for an agent's web searches. It does four things:

1. **Detect.** It inspects every `WebSearch` / `WebFetch` call before it runs and decides whether the query smuggles a guess. See [detection.md](detection.md).
2. **Intervene.** Depending on the *mode*, it records the call silently, warns the agent, or blocks the call and asks the agent to rephrase neutrally. See [hook.md](hook.md) and [configuration.md](configuration.md).
3. **Prevent.** Optionally, it primes each session with a short explanation of the failure, so the agent smuggles less in the first place. See [inoculation.md](inoculation.md).
4. **Measure.** It keeps a local log, renders reports, audits past sessions retroactively and reproduces Shapiro's benchmark. See [report.md](report.md), [audit.md](audit.md) and [bench.md](bench.md).

## Goals

- **Make the invisible visible.** Every search an agent makes can be inspected, scored and explained.
- **Low false-positive rate.** Years, versions, identifiers and numbers the user supplied must never be flagged. A noisy tool gets uninstalled. Quality targets are in [evaluation.md](evaluation.md).
- **Zero friction.** Two commands to install, no API key required, no network calls by default, no measurable latency.
- **Never make things worse.** customs fails open, never auto-approves a tool call, and never sends data anywhere unless explicitly configured. See [privacy-and-safety.md](privacy-and-safety.md).
- **Reproducible numbers.** Anyone can audit their own history or rerun the benchmark and get comparable figures.

## Non-goals

- **Judging answer correctness.** customs checks how the evidence was gathered, not whether the conclusion is right.
- **Fact-checking search results.** Result quality and source reliability are out of scope.
- **General prompt-injection or safety filtering.** Other tools do that.
- **Rewriting the agent's research plan.** customs flags and explains. The agent, which knows its intent, does the rephrasing.
- **Supporting every agent harness in v1.** Live interception targets Claude Code. Other harnesses are supported only in retroactive [audit](audit.md), where their logs are readable.

## Audiences

- **Practitioners** who use Claude Code for research and want trustworthy numbers.
- **Researchers and benchmark builders** who need a per-query bias signal across runs.
- **Educators** who want a concrete, demonstrable lesson about motivated reasoning in agents.

## Credit

The phenomenon, its name and the original measurements are Dan Shapiro's. customs is an independent tool built on that finding and is not affiliated with him.

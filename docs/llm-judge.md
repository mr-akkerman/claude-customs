# LLM judge

> This file owns the **optional model-based refinement** of `suspect` verdicts. It is off by default and never required.

## Scope

- Runs only for queries whose heuristic verdict is `suspect` ([detection.md](detection.md#verdicts)). It never touches `clean` or `smuggled`: the heuristics are authoritative there, which keeps cost and latency bounded and behaviour predictable.
- The judge can move a `suspect` query to `clean` or `smuggled`. It cannot change the claim list or the rewrite.

## Enabling

Set `judge.enabled` ([configuration.md](configuration.md#settings)). The judge calls the Anthropic Messages API and needs `ANTHROPIC_API_KEY` in the environment. If the key is missing, the judge is skipped and the event records `judge: { "verdict": null, "reason": "no_api_key" }`.

## Request

- Model: `judge.model` (default `claude-haiku-5-5`).
- `max_tokens`: 200, no tools, temperature 0.
- Input: the query, the claims with their sourced flags, and at most 2,000 characters of evidence-pool excerpts around values near the claimed ones. The full transcript is never sent.
- Output: strict JSON `{"verdict": "clean" | "smuggled", "reason": "<one sentence>"}`. Anything unparseable keeps the heuristic verdict.

## Prompt contract

The system prompt defines search smuggling in the terms of [glossary.md](glossary.md) and asks one question: *does this query presuppose an answer the searcher has not yet seen evidence for?* It lists the legitimate cases explicitly: values from the user, values from earlier sources, and checking a figure the user asked about.

## Failure handling

A timeout (`judge.timeout_ms`), a network error or a non-200 response keeps the heuristic verdict and records the reason. The judge never blocks the hook beyond its deadline. See [hook.md](hook.md#performance-budget).

## Privacy

Enabling the judge sends query text and short evidence excerpts to the model provider. This is the only feature in customs that sends data off the machine. See [privacy-and-safety.md](privacy-and-safety.md#network).

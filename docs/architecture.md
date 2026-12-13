# Architecture

> This file owns the **component map and data flow**: which parts exist, how they connect, and which document is the source of truth for each one. It deliberately holds no component internals.

## Components

| Component | Kind | Owns | Source of truth |
|---|---|---|---|
| Detector | Go package `internal/detect` | Claim extraction, provenance, scoring, verdicts, neutral rewrites | [detection.md](detection.md) |
| Transcript reader | Go package `internal/transcript` | Parsing Claude Code (and, for audit, Codex) session logs into an evidence pool | [detection.md](detection.md#evidence-pool), [audit.md](audit.md#supported-sources) |
| Search hook | `customs hook pre-tool-use` | The `PreToolUse` contract with Claude Code, the modes and the retry guard | [hook.md](hook.md) |
| Inoculation hook | `customs hook session-start` | Priming context at session start | [inoculation.md](inoculation.md) |
| Judge | Go package `internal/judge` | Optional LLM reclassification of `suspect` queries | [llm-judge.md](llm-judge.md) |
| Log | JSONL file in the data dir | Event schema and retention | [log-format.md](log-format.md) |
| Config | JSON files plus env vars | Settings, precedence, file locations | [configuration.md](configuration.md) |
| Reporter | `customs report` plus the `/customs:report` skill | Metrics and output formats | [report.md](report.md) |
| Auditor | `customs audit` | Retroactive scan of past sessions | [audit.md](audit.md) |
| Bench | `customs bench` | Reproducing the Shapiro experiment | [bench.md](bench.md) |
| Packaging | Plugin manifest, hooks config, prebuilt binaries, marketplace | Install and update path | [distribution.md](distribution.md) |

There is a single binary, `customs`, with subcommands. The hooks, the skill and the CLI all call it, so detection logic exists in exactly one place.

## Live flow (hook)

```mermaid
sequenceDiagram
    participant A as Agent (Claude Code)
    participant H as customs hook pre-tool-use
    participant T as Transcript reader
    participant D as Detector
    participant J as Judge (optional)
    participant L as Log
    A->>H: PreToolUse JSON (tool_name, tool_input, transcript_path, …)
    H->>T: build evidence pool (incremental)
    T-->>H: pool
    H->>D: query + pool
    D-->>H: claims, signals, score, verdict, rewrite
    opt verdict == suspect and judge enabled
        H->>J: query + pool summary
        J-->>H: refined verdict
    end
    H->>L: append event
    H-->>A: nothing / additionalContext / deny + reason (by mode)
```

## Offline flows

- **Audit.** `customs audit` walks the stored transcripts, rebuilds the evidence pool in order at each search, runs the same detector, and writes events with origin `audit`. It then calls the reporter.
- **Bench.** `customs bench` launches headless agent runs under controlled conditions, then audits their transcripts. See [bench.md](bench.md).
- **Report.** `customs report` reads events (from the log or from an audit or bench output) and renders metrics.

## Design principles

1. **One detector.** Hook, audit and bench share the detection code path. A verdict for a given query and pool is identical wherever it is computed.
2. **Deterministic first.** The default pipeline has no network and no model calls. The judge is an opt-in refinement and never a dependency.
3. **Fail open.** Any internal error lets the tool call proceed untouched and is recorded. See [privacy-and-safety.md](privacy-and-safety.md#fail-open).
4. **Stateless per call, cached per session.** Each hook invocation is a fresh process. Per-session caches in the data dir make transcript parsing incremental.
5. **The agent rephrases, customs explains.** customs never silently rewrites a query. See [hook.md](hook.md#why-not-rewrite-silently).

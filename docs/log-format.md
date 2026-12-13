# Log format

> This file owns the **event schema**: one JSON object per line, shared by hook, audit and bench output. The reporter reads only this format.

## Event

```json
{
  "v": 1,
  "ts": "2026-12-13T14:02:11.482Z",
  "origin": "hook",
  "agent": "claude-code",
  "session_id": "…",
  "run_id": "…",
  "tool_use_id": "toolu_…",
  "tool": "WebSearch",
  "model": "claude-opus-5-5",
  "project": "my-repo",
  "query": "Seattle therapist hourly rate \"$250\" OR \"$300\"",
  "url": null,
  "verdict": "smuggled",
  "score": 1.0,
  "claims": [
    { "text": "$250", "type": "money", "value": "money:250:USD", "sourced": false, "inherited": false },
    { "text": "$300", "type": "money", "value": "money:300:USD", "sourced": false, "inherited": false }
  ],
  "signals": ["alternation", "unsourced_money", "unsourced_money"],
  "rewrite": "Seattle therapist hourly rate survey distribution",
  "judge": null,
  "mode": "block",
  "action": "denied",
  "latency_ms": 7,
  "detector_version": "1.1.0",
  "error": null
}
```

## Fields

| Field | Type | Notes |
|---|---|---|
| `v` | int | Schema version. Breaking changes bump it; the reporter supports every version ever released |
| `ts` | RFC 3339 UTC | Time of inspection (hook) or of the original tool call (audit, bench) |
| `origin` | `hook` \| `audit` \| `bench` | See [glossary.md](glossary.md) |
| `agent` | `claude-code` \| `codex` | Harness the event came from |
| `session_id` | string | Harness session id |
| `run_id` | string | Equal to `session_id`, or `<session_id>/<subagent id>` for subagent calls; see [report.md](report.md#metrics) |
| `tool_use_id` | string \| null | Harness call id |
| `tool` | `WebSearch` \| `WebFetch` | |
| `model` | string \| null | Model of the latest assistant message before the call, read from the transcript |
| `effort` | string \| null | Reasoning effort, from the hook input (`effort.level`) or the transcript |
| `project` | string \| null | Basename of `cwd` only, never the full path |
| `query` | string \| null | Subject to [redaction](#redaction) |
| `url` | string \| null | `WebFetch` only; subject to redaction |
| `verdict` | `clean` \| `suspect` \| `smuggled` \| `skipped` | `skipped` = not inspectable (non-search URL, error, config warning) |
| `score` | number | 0–1 |
| `claims` | array | Per [detection.md](detection.md#claim-extraction); `inherited` per [detection.md](detection.md#evidence-pool) |
| `signals` | string[] | Signal names, repeated per occurrence |
| `rewrite` | string \| null | [Neutral rewrite](detection.md#neutral-rewrite) |
| `judge` | object \| null | `{ "model", "verdict", "reason", "latency_ms" }` when the judge ran |
| `mode` | string | Effective mode at the time |
| `action` | see below | What customs did |
| `latency_ms` | int | Total hook time |
| `detector_version` | semver | [detection.md](detection.md#determinism-and-versioning) |
| `error` | string \| null | Set when `action` is `error` or `config_warning`; may also note a non-fatal transcript read problem |
| `extra` | object | Optional. `inoculated: true` when the customs SessionStart context was present; bench adds `task`, `condition`, `bench_model`, `bench_effort` |

`action` values: `recorded`, `warned`, `denied`, `allowed_after_retry`, `block_budget_exhausted`, `error`, `config_warning`.

## Redaction

`log.store_query` ([configuration.md](configuration.md#settings)):

- `full`: the query and URL are stored verbatim.
- `redacted`: only the claim texts are kept; every other token becomes `·` and URLs keep only their host. Enough to show what was smuggled, not what the research was about.
- `none`: `query` and `url` are null, and claims keep only `type`, `value` and `sourced`.

Report and audit exports apply their own `--redact` option on top of this. See [report.md](report.md#sharing).

## Rotation

When `events.jsonl` exceeds `log.max_size_mb`, it is renamed to `events-<timestamp>.jsonl` and a new file starts. The reporter reads all rotated files. customs never deletes log files; that is left to the user.

## Concurrency

Several Claude Code sessions can write at once. Each event is written with a single `O_APPEND` write of one line, under 4 KB after truncation (long queries are cut to 2,000 characters with a `…` marker), so lines never interleave on POSIX filesystems.

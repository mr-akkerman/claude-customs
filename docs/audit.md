# Audit

> This file owns the **retroactive scan**: finding smuggling in sessions that already happened, including sessions from before customs was installed.

## Purpose

Live interception only sees the future. Audit answers "how much has my agent been smuggling all along?" from existing session logs. It works with no hook installed and with every mode setting.

## Command

```
customs audit [--source claude-code|codex|all] [--path <dir>] [--since <date>] [--until <date>]
              [--project <name>] [--out <events.jsonl>] [--report text|md|html|json] [--redact]
```

- Defaults: `--source all`, the standard paths below, all time, writing events to a temp file and printing a `text` report.
- Output events use the schema in [log-format.md](log-format.md) with `origin: "audit"`, then the reporter runs on them ([report.md](report.md)).
- Audit is read-only with respect to the transcripts. It never modifies or uploads them.

## Supported sources

| Source | Default path | Status |
|---|---|---|
| Claude Code | `~/.claude/projects/**/*.jsonl` (session transcripts, including subagent transcripts) | v1 |
| Codex | `~/.codex/sessions/**/*.jsonl` | v1, best effort. The format is not a public contract; the parser is versioned and fails per file, not per run |

For each transcript, audit replays the session in order. At every `WebSearch` / `WebFetch` call (Codex: the equivalent web search tool call), it builds the evidence pool exactly as the hook would at that moment ([detection.md](detection.md#evidence-pool)) and runs the same detector. Because the detector is shared, an audited verdict equals the verdict the hook would have given.

## Inoculation awareness

If a transcript contains the customs `SessionStart` context, its events are tagged `inoculated: true` in an `extra` object, and the report splits metrics by it. See [inoculation.md](inoculation.md#interaction-with-measurement).

## Robustness

- Malformed lines are skipped and counted. A file that cannot be parsed at all is reported by path and skipped.
- Transcripts are streamed, never loaded whole, so memory stays flat for very large histories.
- Progress is printed to stderr for runs over 1,000 files.

## Privacy

Everything stays local. The default report shows queries verbatim because it is meant for the user. Use `--redact` before sharing ([report.md](report.md#sharing)).

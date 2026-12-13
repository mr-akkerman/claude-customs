# Configuration

> This file owns **settings, their defaults, precedence and file locations**. Other documents refer to settings by their dotted key and link here.

## Precedence

From highest to lowest:

1. Environment variables (`CUSTOMS_*`)
2. Project config: `<project>/.claude/customs.json`
3. User config: `<data dir>/config.json`
4. Plugin `userConfig` values set at install time, read from `CLAUDE_PLUGIN_OPTION_MODE` ([distribution.md](distribution.md#plugin-manifest))
5. Built-in defaults

Config files merge key by key. A project file can override `mode` without restating everything else.

## Settings

| Key | Type | Default | Env var | Meaning |
|---|---|---|---|---|
| `mode` | `log` \| `warn` \| `block` | `warn` | `CUSTOMS_MODE` | Reaction to verdicts; see [hook.md](hook.md#behaviour-by-mode) |
| `enabled` | bool | `true` | `CUSTOMS_ENABLED` | Master switch; when false, the hooks exit immediately and record nothing |
| `inoculation.enabled` | bool | `true` | `CUSTOMS_INOCULATE` | See [inoculation.md](inoculation.md) |
| `inoculation.text` | string | built-in | — | Override the injected text |
| `thresholds.suspect` | number | `0.3` | — | Lower bound of `suspect`; see [detection.md](detection.md#verdicts) |
| `thresholds.smuggled` | number | `0.6` | — | Lower bound of `smuggled` |
| `weights.<signal>` | number | per [detection.md](detection.md#signals-and-scoring) | — | Per-signal weight override |
| `provenance.tolerance` | number | `0.005` | — | Relative tolerance for value matching |
| `default_currency` | ISO code | `USD` | — | Currency assumed for `$` |
| `ignore_patterns` | string[] | `[]` | — | Regexes whose matches are never claims |
| `webfetch.inspect` | bool | `true` | — | Inspect search-engine URLs in `WebFetch` |
| `block.max_denies_per_session` | int | `5` | — | See [hook.md](hook.md#retry-guard) |
| `judge.enabled` | bool | `false` | `CUSTOMS_JUDGE` | See [llm-judge.md](llm-judge.md) |
| `judge.model` | string | `claude-haiku-5-5` | `CUSTOMS_JUDGE_MODEL` | Judge model id |
| `judge.timeout_ms` | int | `3000` | — | Judge deadline |
| `log.enabled` | bool | `true` | — | Write events |
| `log.store_query` | `full` \| `redacted` \| `none` | `full` | `CUSTOMS_STORE_QUERY` | How much query text is kept; see [log-format.md](log-format.md#redaction) |
| `log.max_size_mb` | int | `50` | — | Rotation size; see [log-format.md](log-format.md#rotation) |

An invalid value falls back to that key's default, and a single `config_warning` event is recorded per session. Bad config never disables protection silently and never breaks the agent.

## File locations

| What | Path |
|---|---|
| Data dir | `CUSTOMS_DATA_DIR` if set (bench uses this to keep its hook logs apart); else `${CLAUDE_PLUGIN_DATA}` when run as a plugin; otherwise `$XDG_DATA_HOME/customs`, falling back to `~/.local/share/customs` |
| Event log | `<data dir>/events.jsonl` (rotated files: `events-<timestamp>.jsonl`) |
| Per-session state | `<data dir>/sessions/<session_id>.json` (evidence cache offset and values, retry guard) |
| User config | `<data dir>/config.json` |
| Project config | `<cwd>/.claude/customs.json`, searching upward to the git root |

Nothing is ever written under `${CLAUDE_PLUGIN_ROOT}`: that directory is replaced on every plugin update.

Per-session state files older than 7 days are pruned by the next hook invocation.

## Example

```json
{
  "mode": "block",
  "ignore_patterns": ["\\bSKU-\\d+\\b"],
  "judge": { "enabled": true }
}
```

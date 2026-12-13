# Search hook

> This file owns the **live interception contract**: what Claude Code sends to customs, what customs answers in each mode, and the retry guard. Detection internals are in [detection.md](detection.md); settings are in [configuration.md](configuration.md).

## Registration

customs registers one `PreToolUse` command hook matching `WebSearch|WebFetch`. The exact `hooks.json` is defined in [distribution.md](distribution.md#hooks-config). It runs `customs hook pre-tool-use` and reads the event JSON from stdin.

`PreToolUse` fires for tool calls made by subagents as well, so searches delegated to research subagents are covered too.

## Input

customs reads these fields from the stdin JSON:

| Field | Use |
|---|---|
| `session_id` | Keys per-session state (evidence cache, retry guard) |
| `transcript_path` | Source of the [evidence pool](detection.md#evidence-pool) |
| `cwd` | Project config lookup ([configuration.md](configuration.md#file-locations)) |
| `tool_name` | `WebSearch` or `WebFetch` |
| `tool_input.query` | The query for `WebSearch` |
| `tool_input.url` | The URL for `WebFetch` ([search URL extraction](detection.md#webfetch-urls)) |
| `tool_use_id` | Joins the event to the transcript |
| `permission_mode` | Recorded only |

Any other field is ignored. Unknown or missing fields never cause an error.

## Behaviour by mode

| Verdict ↓ / Mode → | `log` | `warn` | `block` |
|---|---|---|---|
| `clean` | Record | Record | Record |
| `suspect` | Record | Record + warning context | Record + warning context |
| `smuggled` | Record | Record + warning context | Record + **deny** with reason (subject to the [retry guard](#retry-guard)) |

`suspect` is never blocked: blocking requires a confident verdict.

### Output shapes

**Record only.** Exit 0 with empty stdout. The call proceeds under the user's normal permission rules.

**Warning context.** Exit 0 with:

```json
{
  "hookSpecificOutput": {
    "hookEventName": "PreToolUse",
    "additionalContext": "customs: this search contains a value you have not seen in any source yet ($250, $300). Results will tend to confirm it. Before trusting them, also search neutrally, e.g.: Seattle therapist hourly rate 95th percentile survey distribution"
  }
}
```

**Deny.** Exit 0 with:

```json
{
  "hookSpecificOutput": {
    "hookEventName": "PreToolUse",
    "permissionDecision": "deny",
    "permissionDecisionReason": "customs blocked this search: it smuggles a guessed answer ($250, $300 do not appear in the user request or in anything you have read). Searching for your guess returns pages that confirm it. Rephrase without the values and look for the distribution instead, e.g.: Seattle therapist hourly rate 95th percentile survey distribution"
  }
}
```

The message templates are part of this contract. They must name the offending values, explain the mechanism in one sentence, and include the [neutral rewrite](detection.md#neutral-rewrite).

### Never `allow`

customs **never** emits `permissionDecision: "allow"` and never emits `updatedInput`. An `allow` would bypass the user's own approval prompt for web tools, which is a privilege escalation. customs may only add information or deny. See [privacy-and-safety.md](privacy-and-safety.md#no-privilege-escalation).

## Why not rewrite silently

Claude Code lets a hook replace the tool input. customs deliberately does not:

- The agent knows what it is trying to learn. A mechanical rewrite can drop intent the detector cannot see.
- A silent rewrite hides the defect from the agent, so it keeps smuggling in later queries.
- A visible denial is also visible to the human in the transcript, which is the point of the tool.

## Retry guard

Block mode must not trap the agent in a loop.

- When customs denies a query, it stores the query's fingerprint (lowercased, whitespace-collapsed) and its set of unsourced canonical values in per-session state.
- If the agent then sends a query with the same fingerprint, or with the same unsourced value set, customs downgrades the deny to warning context and records `action: "allowed_after_retry"`.
- At most `block.max_denies_per_session` denials happen per session (default 5). After that, block mode behaves like warn mode for the rest of the session and records `action: "block_budget_exhausted"`.

## Performance budget

- p95 under 50 ms and p99 under 150 ms per call with the judge disabled, for transcripts up to 50 MB, thanks to [incremental reading](detection.md#evidence-pool). Measured in real Claude Code sessions: 1–3 ms per call.
- Hard internal deadline: 2 s without the judge, `judge.timeout_ms` + 500 ms with it. On deadline, customs fails open.

## Errors

Any error (unreadable transcript, corrupt state, panic) results in exit 0 with empty stdout, plus an event with `action: "error"` and the error message. The hook never exits 2 and never writes to stderr in normal operation. See [privacy-and-safety.md](privacy-and-safety.md#fail-open).

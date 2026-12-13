# Privacy and safety

> This file owns the **guarantees customs makes** to the people who install it. Any feature that would weaken one of these must change this file first.

## Local by default

- With the default config, customs makes no network calls. Detection, logging, reports, audit and inoculation are fully offline.
- There is no telemetry, analytics, update ping or crash reporting.

## Network

The only feature that sends data off the machine is the [LLM judge](llm-judge.md). It is off by default, needs the user's own API key, and sends only the query, claims and bounded evidence excerpts. [bench.md](bench.md) runs the user's own agent CLI, which talks to its provider as it normally would.

## No privilege escalation

- customs never returns `permissionDecision: "allow"` and never rewrites tool input. It can add context or deny, nothing else. See [hook.md](hook.md#never-allow).
- customs never edits Claude Code settings, permissions or other hooks.

## Fail open

Any internal failure lets the tool call proceed exactly as if customs were not installed, and records an `error` event ([log-format.md](log-format.md)). A broken customs must never break the agent.

## Data at rest

- Logs and state live only in the data dir ([configuration.md](configuration.md#file-locations)), readable by the user only (files created `0600`, directories `0700`).
- Project names are stored as `cwd` basenames, never full paths.
- Query storage can be reduced or disabled ([log-format.md](log-format.md#redaction)), and reports can be redacted for sharing ([report.md](report.md#sharing)).

## Untrusted content

Transcripts contain web pages and other untrusted text. customs treats them strictly as data: values are extracted by pattern and never executed, interpreted as config, or used to build commands. The inoculation text never tells the agent to fetch anything ([inoculation.md](inoculation.md#default-text)).

## Supply chain

- Binaries are built in CI from tagged sources, with checksums published alongside them ([distribution.md](distribution.md#release-process)).
- No runtime dependencies beyond the Go standard library and one well-audited YAML parser for bench task files.

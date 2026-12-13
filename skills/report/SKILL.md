---
name: report
description: Show the customs search-smuggling report — how often this agent typed its own guessed answers into web searches, the worst offending queries, and neutral rewrites. Use when the user asks about customs, search smuggling, biased searches, or wants the report.
argument-hint: "[audit] [--since 30d] [--redact]"
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/customs" *)
---

Run the customs CLI and summarize what it found.

1. Choose the command:
   - If the user said "audit", or asked about past or older sessions, run
     `"${CLAUDE_PLUGIN_ROOT}/bin/customs" audit --since 30d --report html --out "${CLAUDE_PLUGIN_DATA}/reports/customs-audit.html"`
   - Otherwise run
     `"${CLAUDE_PLUGIN_ROOT}/bin/customs" report --since 30d --format html --out "${CLAUDE_PLUGIN_DATA}/reports/customs-report.html"`
   - Pass through any `--since`, `--project` or `--redact` the user asked for.
2. Run the same command again with `--format text` (or `--report text` for audit) and without `--out`, to read the numbers.
3. Open the HTML file for the user (`open` on macOS, `xdg-open` on Linux) and give its path.
4. Summarize in 3–5 sentences: runs that smuggled (with counts), searches that smuggled, the top 2–3 offending queries with the smuggled values, and their neutral rewrites. Do not add numbers that are not in the output.

If there are no events yet, say so and suggest `/customs:report audit` to scan past sessions.

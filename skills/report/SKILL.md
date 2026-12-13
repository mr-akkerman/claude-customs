---
name: report
description: Show the customs search-smuggling report — how often this agent typed its own guessed answers into web searches, the worst offending queries, and neutral rewrites. Use when the user asks about customs, search smuggling, biased searches, or wants the report.
argument-hint: "[audit] [all] [--since 30d] [--redact]"
allowed-tools: Bash("${CLAUDE_PLUGIN_ROOT}/bin/customs" *), Bash(open *), Bash(xdg-open *)
---

Run the customs CLI and summarize what it found.

1. Build the arguments:
   - Period: `--since 30d`, unless the user named another period.
   - Project: `--project <name>`, where `<name>` is the last path component of the current working directory. Leave it out if the user said "all" or asked about every project.
   - Add `--redact` if the user asked for it or wants to share the report.
2. Read the numbers first, as text:
   - If the user said "audit", or asked about past or older sessions: `"${CLAUDE_PLUGIN_ROOT}/bin/customs" audit <arguments> --report text`
   - Otherwise: `"${CLAUDE_PLUGIN_ROOT}/bin/customs" report <arguments> --format text`
3. If the output says there are no events or no inspected searches, say so, suggest `/customs:report audit` (or `all` if a project filter was used), and stop. Do not write or open an HTML file.
4. Otherwise write the HTML report with the same command plus `--out "${CLAUDE_PLUGIN_DATA}/reports/customs-report.html"`, using `--report html` for audit or `--format html` for report. Open it (`open` on macOS, `xdg-open` on Linux) and give its path.
5. Summarize in 3–5 sentences: runs that smuggled (with counts), searches that smuggled, the top 2–3 offending queries with the smuggled values, and their neutral rewrites. Do not add numbers that are not in the output.

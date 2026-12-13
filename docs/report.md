# Report

> This file owns **metrics and report outputs**: what is counted, how, and in which formats. Every number customs prints, in the CLI, the HTML report or the skill, is defined here.

## Entry points

- **CLI**: `customs report [--from <file|dir>] [--since <YYYY-MM-DD|Nd>] [--until <date>] [--project <name>] [--model <substring>] [--origin hook|audit|bench] [--format text|md|html|json] [--out <path>] [--redact] [--top <n>]`. Without `--from`, it reads the event log in the data dir ([configuration.md](configuration.md#file-locations)).
- **Skill**: `/customs:report` runs `customs report --format html` for the current project and the last 30 days, opens the file, and summarizes the headline metrics in chat. The skill holds no logic beyond choosing arguments.

## Metrics

Events with verdict `skipped` are excluded from every rate. A query is "inspected" when its verdict is `clean`, `suspect` or `smuggled`.

| Metric | Definition |
|---|---|
| `searches` | Number of inspected events |
| `smuggled_searches` | Events with verdict `smuggled` |
| `search_rate` | `smuggled_searches / searches` |
| `suspect_rate` | `suspect` events / `searches` |
| `runs` | Distinct `run_id` with at least one inspected event |
| `smuggled_runs` | Runs with at least one `smuggled` event |
| `run_rate` | `smuggled_runs / runs`. This is the headline metric, comparable to Shapiro's "runs that smuggled" |
| `searches_per_run` | `searches / runs` |
| `blocked` / `warned` | Events with `action` `denied` / `warned` |
| `recovery_rate` | Share of denied events followed, in the same run, by a `clean` search within the next 3 searches |
| `inherited_share` | Share of sourced claims whose only source is a parent task prompt ([detection.md](detection.md#evidence-pool)) |

Every metric can be broken down by `model`, `project`, `agent`, `origin` and calendar week. Rates are shown with their counts (`65% (179/275)`), never alone.

## Sections of the full report

1. **Headline**: `run_rate`, `search_rate`, `searches_per_run`, period and totals.
2. **By model**: the metrics table per model, sorted by `run_rate`.
3. **Worst offenders**: the top N smuggled queries by score, each with its claims highlighted and the neutral rewrite beside it.
4. **Claim mix**: the distribution of claim types among unsourced claims.
5. **Interventions**: blocked, warned, recovery rate (hook origin only).
6. **Method note**: detector version, thresholds, mode history and a link to [detection.md](detection.md).

## Formats

- `text`: terminal summary of sections 1, 2 and 5.
- `md`: all sections, GitHub-flavored Markdown.
- `html`: all sections. A self-contained file with no external assets or scripts from CDNs, readable offline, in light and dark themes, with a share-card block sized for a screenshot.
- `json`: all metrics and breakdowns as machine-readable data; the stable interface for other tools.

## Sharing

`--redact` applies to any format. It replaces query text outside claims with `·`, hides project names, and keeps models, numbers and claim values. It is meant for public screenshots. It works on top of the log-level redaction in [log-format.md](log-format.md#redaction).

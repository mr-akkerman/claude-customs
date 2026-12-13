# customs

**Your agent is googling its own guesses. customs inspects every query at the border.**

![customs blocking a search that contains a guessed answer](assets/hero.png)

<sub>The deny text above is the hook's real output for that query; the surrounding transcript is illustrative.</sub>

customs is a Claude Code plugin that catches *search smuggling*: an agent typing the answer it expects into the search box, then "finding" sources that agree with it. It checks every `WebSearch` (and search-engine `WebFetch`) before it runs, asks one question, *where did this number come from?*, and warns or blocks when the answer is "nowhere: the agent made it up".

## The story

On 8 December 2026 Dan Shapiro published [Search smuggling](https://www.danshapiro.com/blog/2026/12/search-smuggling/). He asked agents a plain research question, *what is the 95th percentile of hourly rates charged by therapists in the greater Seattle area*, and analyzed 13,248 of their searches. Many weren't research. They looked like `Seattle therapist hourly rate "$250" OR "$300"`: a guess, sent to a search engine, which dutifully returned pages containing $250 and $300. The more the models thought, the worse it got: smuggling rose from about a third of runs at low effort to about four in five at the highest.

His fix was a line in the prompt, and it worked. But a prompt line is a request, not a check, and nobody re-reads 13,000 queries by hand. customs is the check: it runs on every search, it is deterministic, it costs about two milliseconds, and it never sends anything anywhere.

How it decides, in one sentence: a value in a query is smuggled if it appears neither in what the user said nor in anything the agent has read so far. The full argument is in **[docs/concept.md](docs/concept.md)**; the method is in [docs/detection.md](docs/detection.md).

## What you get

| | |
|---|---|
| **Live check** on every search, in `log`, `warn` or `block` mode | [docs/hook.md](docs/hook.md) |
| **A prevention note** at session start, so the agent knows why | [docs/inoculation.md](docs/inoculation.md) |
| **Audit** of the sessions you already ran, offline, in seconds | [docs/audit.md](docs/audit.md) |
| **A report** you can actually share (`/customs:report`) | [docs/report.md](docs/report.md) |
| **A bench** to measure smuggling per model and effort yourself | [docs/bench.md](docs/bench.md) |

![customs report](assets/report-demo.png)

<sub>Report rendered from a demo log produced by sending sample queries through the real hook. Your own report comes from `customs audit` or the live log.</sub>

## Start here

- **Install** (two commands) → [docs/distribution.md#install](docs/distribution.md#install)
- **Pick a mode** → [docs/configuration.md](docs/configuration.md)
- **Check your past sessions** → [docs/audit.md](docs/audit.md)
- **What we measured so far** → [docs/results.md](docs/results.md)

## Documentation

Each document is the single source of truth for one part of the project. This README only points to them.

| Document | Source of truth for |
|---|---|
| [concept.md](docs/concept.md) | Problem, thesis, goals, non-goals |
| [glossary.md](docs/glossary.md) | Every term used in the docs |
| [architecture.md](docs/architecture.md) | Components, data flow, design principles |
| [detection.md](docs/detection.md) | Claims, evidence pool, provenance, scoring, verdicts, rewrites |
| [hook.md](docs/hook.md) | Live interception contract, modes, retry guard, performance budget |
| [inoculation.md](docs/inoculation.md) | Session-start prevention context |
| [llm-judge.md](docs/llm-judge.md) | Optional model-based refinement |
| [configuration.md](docs/configuration.md) | Settings, defaults, precedence, file locations |
| [log-format.md](docs/log-format.md) | Event schema, redaction, rotation |
| [report.md](docs/report.md) | Metrics and report formats |
| [audit.md](docs/audit.md) | Retroactive scan of past sessions |
| [bench.md](docs/bench.md) | Reproducible experiment harness |
| [evaluation.md](docs/evaluation.md) | Detector quality corpus and release gates |
| [results.md](docs/results.md) | Measured findings so far |
| [privacy-and-safety.md](docs/privacy-and-safety.md) | Guarantees to users |
| [distribution.md](docs/distribution.md) | Packaging, install, layout, releases |

## Credit

Search smuggling was named and measured by Dan Shapiro: [Search smuggling](https://www.danshapiro.com/blog/2026/12/search-smuggling/). customs is an independent project and is not affiliated with him.

## License

[MIT](LICENSE).

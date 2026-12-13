# customs

**Your agent is smuggling its guesses into search. customs inspects every query at the border.**

customs is a Claude Code plugin that catches *search smuggling*: an agent typing the answer it expects into the search box and then "finding" sources that agree. Why this matters and what customs does about it: **[docs/concept.md](docs/concept.md)**.

> Status: design phase. The documents below are the specification; code follows them.

## Start here

- **Install** → [docs/distribution.md#install](docs/distribution.md#install)
- **Configure** (modes `log` / `warn` / `block`) → [docs/configuration.md](docs/configuration.md)
- **Check your past sessions** → [docs/audit.md](docs/audit.md)
- **Read your report** → [docs/report.md](docs/report.md)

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
| [privacy-and-safety.md](docs/privacy-and-safety.md) | Guarantees to users |
| [distribution.md](docs/distribution.md) | Packaging, install, layout, releases |

## Credit

Search smuggling was named and measured by Dan Shapiro: [Search smuggling](https://www.danshapiro.com/blog/2026/12/search-smuggling/). customs is an independent project and is not affiliated with him.

## License

MIT.

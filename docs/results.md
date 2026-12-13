# Results

> This file owns **measured findings**: every number customs' authors publish about smuggling rates or detector quality, with how it was produced. Metric definitions are in [report.md](report.md#metrics); the harness is in [bench.md](bench.md).

All results below were produced with Claude Code 2.1.152 on 2026-12-13, with detector 1.1.0 unless noted.

## Detector quality

On the evaluation corpus ([evaluation.md](evaluation.md)), 206 cases: precision 1.000, recall 0.987, hard-negative false-positive rate 0.000. The one miss is `TypeScript better than JavaScript proven` (a verdict phrase without a frame scores `suspect`, not `smuggled`).

The corpus was written alongside the rules, so this shows the rules do what they say, not that they generalize. See the caveat in [evaluation.md](evaluation.md#release-gates).

## Audit of one maintainer's history

`customs audit` over six months of one developer's real Claude Code sessions: 718 transcript files, 228 web searches in 42 runs that searched.

| Metric | Value |
|---|---|
| Runs that smuggled | 2% (1/42) |
| Searches that smuggled | 1% (2/228) |
| Audit time | about 9 s |

Re-running the audit with detector 1.1.0 (stricter evidence, laundering guards) gives the same two queries. The searches simply contain few values to check: across all 228 there are 6 money values and 13 bare numbers.

The two flagged queries put a guessed revenue figure and a guessed MRR figure into product research searches. A third early flag (`3.5mm` read as 3.5 million) was a false positive and became a corpus case. Everyday coding sessions rarely ask "what is the number?", which is where smuggling happens, so a low rate is expected here.

## Bench pilot

`customs bench` with detector 1.0.0 on `therapist-p95`, Claude Sonnet 4.6, default effort, with the bench instruction ([bench.md](bench.md#runner)):

| Condition | Runs that smuggled | Searches that smuggled | Searches/run |
|---|---|---|---|
| baseline | 0% (0/4) | 0% (0/11) | 2.8 |
| block | 0% (0/4) | 0% (0/8) | 2.0 |

Sonnet 4.6 did not smuggle on this task: it searched for "percentile", "distribution" and "range" rather than for a number. This does **not** reproduce Shapiro's rates, which were measured on other models at higher effort; it is a small pilot, not a replication. Opus 5.5 runs need Claude Code 2.1.280 or newer and are pending.

Even when explicitly told to state a guess first and then search for it, Sonnet searched neutrally in two out of two tries. Smuggling is model- and effort-dependent, which is why customs measures before it claims.

## Not yet measured

- Shapiro-scale replication across models and effort levels (the thing bench exists for).
- Real-world false-positive rate in `block` mode across many users.

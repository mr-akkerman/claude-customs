# Inoculation

> This file owns the **prevention layer**: the context customs injects at session start to make smuggling less likely before any search happens.

## Why

Shapiro reports that simply pointing the agent at an explanation of the failure cut smuggled queries from 42/131 to 0/190 in his tests. Prevention is cheap, and the detection layer ([hook.md](hook.md)) then catches what slips through.

## Mechanism

A `SessionStart` command hook runs `customs hook session-start` and prints:

```json
{
  "hookSpecificOutput": {
    "hookEventName": "SessionStart",
    "additionalContext": "<inoculation text>"
  }
}
```

It is controlled by `inoculation.enabled` and `inoculation.text` ([configuration.md](configuration.md#settings)). When `enabled` is false or `mode` is `log`, nothing is printed: `log` mode exists to measure undisturbed behaviour.

## Default text

Written for customs. It does not quote Shapiro's post, and it fetches nothing:

> When researching facts, numbers or conclusions with web search, do not put your expected answer into the query. Searching for a guessed value (for example a specific price, percentage, or "X is safe") returns pages that contain that value, which then look like confirmation. Search for the quantity or question itself, prefer sources that describe a distribution (surveys, datasets, official statistics), and only compare against your expectation after reading them. This session runs customs, which flags searches containing values that do not appear in the user's request or in sources you have already read.

The phrase "This session runs customs" is the marker [audit](audit.md#inoculation-awareness) uses to detect inoculated sessions; customs appends it to custom texts that lack it.

Requirements for any replacement text:

- At most about 120 words, to keep the context cost negligible.
- States the mechanism, not just a rule: agents follow reasons better than bans.
- Contains no instruction to fetch a URL. That costs a network call and turns a third-party page into an instruction channel.

## Interaction with measurement

Inoculation changes the behaviour being measured. For that reason:

- [bench.md](bench.md) treats it as an explicit experimental condition.
- [audit.md](audit.md) can split results by whether inoculation was active, detected via the customs `SessionStart` context in the transcript.

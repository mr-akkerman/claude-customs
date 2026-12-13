# Distribution

> This file owns **packaging, installation, repository layout and releases**. Install instructions anywhere else link here.

## Install

In Claude Code:

```
/plugin marketplace add OWNER/customs
/plugin install customs@customs
```

`OWNER` is the GitHub account that hosts the public repository. Restart the session afterwards. Uninstall with `/plugin uninstall customs@customs`.

The CLI (for `audit`, `report`, `bench` outside Claude Code) is the same binary the plugin ships. It is also available as:

- `go install github.com/OWNER/customs/cmd/customs@latest`
- prebuilt archives on the GitHub Releases page

## Repository layout

The repository is both the plugin and its own marketplace.

```
customs/
├── .claude-plugin/
│   ├── plugin.json            # plugin manifest
│   └── marketplace.json       # single-plugin marketplace, source "./"
├── hooks/
│   └── hooks.json             # PreToolUse + SessionStart registration
├── skills/
│   └── report/SKILL.md        # /customs:report
├── bin/
│   ├── customs                # POSIX launcher script (selects the platform binary)
│   ├── customs-darwin-arm64
│   ├── customs-darwin-amd64
│   ├── customs-linux-amd64
│   └── customs-linux-arm64
├── cmd/customs/               # CLI entry point
├── internal/                  # detect, transcript, judge, hook, config, logx, report, audit, bench
├── bench/tasks.yaml
├── testdata/corpus/
├── docs/
├── README.md
└── LICENSE                    # MIT
```

## Plugin manifest

`.claude-plugin/plugin.json` declares `name: "customs"`, `version`, `description`, `author`, `homepage`, `repository`, `license: "MIT"`, `keywords`, and `userConfig` for `mode` (`log` | `warn` | `block`). The skill and hooks use the default `skills/` and `hooks/` locations.

## Hooks config

`hooks/hooks.json`:

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "WebSearch|WebFetch",
        "hooks": [
          { "type": "command", "command": "\"${CLAUDE_PLUGIN_ROOT}\"/bin/customs hook pre-tool-use", "timeout": 10 }
        ]
      }
    ],
    "SessionStart": [
      {
        "hooks": [
          { "type": "command", "command": "\"${CLAUDE_PLUGIN_ROOT}\"/bin/customs hook session-start", "timeout": 5 }
        ]
      }
    ]
  }
}
```

## Binaries in the repo

Claude Code installs plugins from git and does not run a build step, so prebuilt binaries are committed under `bin/` for each tagged release. `bin/customs` is a small POSIX `sh` launcher that maps `uname -s`/`uname -m` to the right file and `exec`s it. On an unsupported platform it exits 0 silently, failing open ([privacy-and-safety.md](privacy-and-safety.md#fail-open)).

Windows is not supported in v1.

Binaries are built with `CGO_ENABLED=0`, `-trimpath` and `-ldflags "-s -w"`, keeping each under about 5 MB.

## Release process

1. CI on every PR: `go vet`, unit tests, `make eval` ([evaluation.md](evaluation.md#release-gates)), `claude plugin validate .`.
2. A tag `vX.Y.Z` triggers goreleaser: it builds the four binaries, publishes archives and `checksums.txt` to GitHub Releases, and opens a PR that updates `bin/` and the `version` in `plugin.json`.
3. Merging that PR makes the release installable through the marketplace.

Versioning: semver. The plugin version, the CLI version and the `detector_version` ([detection.md](detection.md#determinism-and-versioning)) are reported separately. The detector version changes only when verdicts can change.

## Local development

```
make build
claude --plugin-dir .
```

Runs Claude Code with the working copy of the plugin. `make install-dev` symlinks the built binary into `bin/` for the host platform.

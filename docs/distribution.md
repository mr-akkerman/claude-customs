# Distribution

> This file owns **packaging, installation, repository layout and releases**. Install instructions anywhere else link here.

## Install

In Claude Code:

```
/plugin marketplace add mr-akkerman/claude-customs
/plugin install customs@claude-customs
```

Restart the session afterwards. Uninstall with `/plugin uninstall customs@claude-customs`.

The CLI (for `audit`, `report`, `bench` outside Claude Code) is the same binary the plugin ships. It is also available as:

- `go install github.com/mr-akkerman/claude-customs/cmd/customs@latest`
- prebuilt archives on the GitHub Releases page

## Repository layout

The repository is both the plugin and its own marketplace.

```
claude-customs/
├── .claude-plugin/
│   ├── plugin.json            # plugin manifest
│   └── marketplace.json       # single-plugin marketplace "claude-customs", source "./"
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
├── bench/tasks.json
├── testdata/corpus/
├── docs/
├── assets/                    # README images (hero.html is the hero source)
├── .github/workflows/         # ci.yml, release.yml
├── README.md
└── LICENSE                    # MIT
```

## Plugin manifest

`.claude-plugin/plugin.json` declares `name: "customs"`, `version`, `description`, `author`, `homepage`, `repository`, `license: "MIT"`, `keywords`, and a string `userConfig` field `mode` (default `warn`). Hooks receive it as `CLAUDE_PLUGIN_OPTION_MODE`; an invalid value falls back to the default ([configuration.md](configuration.md#settings)). The `options` picker key is not used because Claude Code versions before 2.1.271 reject it. The skill and hooks use the default `skills/` and `hooks/` locations.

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

Binaries are built with `CGO_ENABLED=0`, `-trimpath` and `-ldflags "-s -w"` (`make binaries`); each is about 9 MB.

## Release process

1. CI on every push and PR: `go vet`, `gofmt`, unit tests, the evaluation gates ([evaluation.md](evaluation.md#release-gates)), and a JSON check of the plugin manifests.
2. Releasing: bump `version` in `plugin.json`, run `make binaries VERSION=vX.Y.Z`, commit `bin/`, tag `vX.Y.Z` and push. The release workflow rebuilds the binaries from the tag and publishes archives plus `checksums.txt` to GitHub Releases.
3. The marketplace serves whatever is on the default branch, so the commit with the new `bin/` is the release.

Versioning: semver. The plugin version, the CLI version and the `detector_version` ([detection.md](detection.md#determinism-and-versioning)) are reported separately. The detector version changes only when verdicts can change.

## Local development

```
make build
claude --plugin-dir .
```

Runs Claude Code with the working copy of the plugin. `make install-dev` symlinks the built binary into `bin/` for the host platform.

# Working on mcat

Run the mcat build and checks from the repository root. The root Go module owns
the CLI and Bubble Tea models. Shared rendering, themes, configuration, keys,
history, and caching live under `internal/`. `tools/tmux-mcp` has its own Go
module. `sample/` is embedded in mcat. `testdata/` supplies test fixtures.

## Skills

Use the skill that matches the work. Read its current instructions before using
it. If it is unavailable, use the repository guidance linked below.

| Task | Skill |
| --- | --- |
| Change how Bubble Tea, Bubbles, Lip Gloss, or Huh work together | `charm-tui` |
| Change message routing, commands, or the program lifecycle | `bubbletea` |
| Change widget behavior or terminal layout and styling | `bubbles` for widgets or `lipgloss` for styling |
| Diagnose an unexplained failure or slowdown | `diagnosing-bugs` |
| Add or repair Go tests | `code-testing` |
| Edit repository instructions for agents | `writing-for-agents` |

## Maintenance

- Keep the diff scoped to the task and preserve existing work in the checkout.
  Apply `gofmt` to changed Go files and review the resulting diff.
- Preserve CLI arguments, exit behavior, default bindings, and compatibility
  with existing config and history files unless the task changes those contracts.
  When a user-facing contract changes, update the relevant help text, examples,
  and docs. Follow the [extension checklists](docs/development.md#extending-mcat)
  for key bindings, themes, and lint rules.
- Keep Bubble Tea dependencies in the UI. Reuse the existing Bubbles widgets and
  Lip Gloss styling. Keep layout and mouse hit-testing in agreement by using the
  same pane geometry and measuring ANSI-styled text in terminal cells.
- Keep file I/O and rendering in commands off the UI loop. Pass render options as
  a snapshot and treat cached documents as immutable. Preserve cancellation and
  stale-result checks. If a new input changes the rendered output, account for it
  in the cache key or invalidation. See [opening files](docs/architecture.md#opening-files).
- Use the existing config edit and atomic write paths for settings changes.
  Preserve unrelated YAML keys and test saves against existing config files when
  changing persistence.
- For behavior regressions the existing suite would miss, add a focused test at
  the CLI, model, or package boundary that exposes the behavior. Use `t.TempDir()`
  for writable fixtures and the `press`, `send`, and `settle` helpers for model
  tests. Drive `Update` directly when testing pending commands. See the
  [test guide](docs/development.md#tests).

## Verification

- For mcat source or dependency changes, run `go test ./...` and `go vet ./...`.
  For test-only changes, run the affected Go tests. Run checks for `tools/tmux-mcp`
  from that module when it changes.
- For background rendering or shared cache changes, run `go test -race ./...`.
  For parallel rendering changes or Glamour or Goldmark upgrades, run
  `MCAT_EXHAUSTIVE_RENDER_TESTS=1 go test -run 'Chunked|EveryCut' ./internal/doc`
  to compare the output with a single render.
- For TUI changes, compare the pins in `go.mod` with the latest stable v2 releases.

  ```sh
  go list -m charm.land/lipgloss/v2@latest charm.land/bubbles/v2@latest charm.land/bubbletea/v2@latest
  ```

  Update outdated pins and verify the affected flows in a terminal after any
  upgrade. For layout and input changes, exercise the affected flow at a normal
  and a narrow size. Use [the tmux review tool](docs/development.md#watch-mcat-through-tmux)
  when available.
- For performance changes, compare the affected benchmark before and after under
  the same conditions. See [reproducing measurements](docs/performance.md#reproduce-the-measurements).
- For changes to linted docs or lint rules, run `go test -run '^TestDocsLintClean$' .`.
  For packaging or installer changes, run the [archive smoke test](docs/development.md#local-packaging)
  and verify `./install.sh --dir /tmp/mcat-test` and `--uninstall`.
- CI checks run in `.github/workflows/ci.yml` (formatting, `go vet`, `go test -race`,
  coverage, `tools/tmux-mcp`, packaging smoke, and `install.sh`).
- Review the final diff for scope and whitespace. Report the checks run and any
  checks that could not be completed.

## Version and build

When a completed change alters the inputs used to build mcat, including embedded
assets or build dependencies, bump `version` in `main.go` once per change set.
Choose a version with higher precedence under [SemVer 2.0.0](https://semver.org/spec/v2.0.0.html).
During a beta series, advance the prerelease for the same release target. For
stable releases, bump patch for compatible fixes, minor for compatible features,
and major for breaking changes.

After the bump, run `go build -o ./mcat .` from the repository root and verify
that `./mcat --version` prints the new version. Skip the version bump and binary
rebuild for documentation, planning, agent instruction, and test-only edits.

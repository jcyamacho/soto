# Development

This document explains how to check, test, and release soto.
[Architecture](architecture.md) describes how the code is organized.

## Checks

`mise.toml` pins the versions of Go, golangci-lint, and svu, and defines the
tasks:

```sh
mise install      # install the pinned tools, once
mise run check    # lint, test, and build
```

| Task    | Command               | Checks                                     |
| ------- | --------------------- | ------------------------------------------ |
| `lint`  | `golangci-lint run`   | Formatting, static analysis, import rules  |
| `test`  | `go test -race ./...` | The tests, with the race detector          |
| `build` | `go build ./...`      | That every package compiles                |
| `check` | The three tasks above | Everything that a change must pass         |

`.golangci.yml` configures the linter. Besides the default linters, it enables
linters for these rules:

- **Imports.** `depguard` allows each package only the imports in its list.
- **Global state.** `forbidigo` forbids the arguments, the streams, and the
  environment of the process outside `cli.Main`. `gochecknoglobals` and
  `gochecknoinits` forbid global variables and `init` functions, and `reassign`
  forbids changes to the variables of other packages.
- **Errors.** `errorlint` finds comparisons and type assertions that miss a
  wrapped error. `nilerr`, `nilnesserr`, and `nilnil` find a function that hides
  an error or returns no result and no error. `errname` checks the names of
  error types and values.
- **States.** `exhaustive` finds a `switch` that does not name every constant of
  a type. A new state therefore cannot get the text of another one by accident.
- **Interrupts.** `noctx` and `fatcontext` check that every program that soto
  starts gets the context, so that an interrupt reaches it.
- **Unneeded code.** `modernize` finds code that a newer Go feature makes
  simpler. `unparam`, `unconvert`, and `wastedassign` find parameters, type
  conversions, and assignments without a use.
- **Common mistakes.** `gocritic`, `revive`, `makezero`, and `recvcheck` find
  them in the code, and `usetesting` in the tests.
- **Exceptions.** `nolintlint` requires that a `//nolint` comment names the
  linter and gives the reason.
- **Format.** `gofumpt` and `gci` format the code and the imports, and
  `nlreturn` requires an empty line before `return`.

The GitHub Actions workflow `.github/workflows/check.yml` runs
`mise run check` for every pull request to `main` and every push to `main`. It
runs on Linux and on macOS, because soto supports both and its path handling
differs between them.

## Tests

The tests in `internal/cli` run complete commands against real Git
repositories in temporary directories, with local bare repositories as
remotes. Each test builds its own home directory, config directory, and
workspace root, so the tests run in parallel. The test process points
`GIT_CONFIG_GLOBAL` to its own file, so the Git configuration of the user does
not affect the results.

The tests in `internal/workspace` cover the functions that only decide, with one
table of cases for each function: what `create` does in a repository, which base
branch it uses, what it fetches, when a workspace is merged, and when `remove`
keeps a worktree or a branch. A new case of such a rule belongs there. The tests
in `internal/cli` then show that the commands read the facts correctly.

The tests in `internal/config` cover the rules of the settings files.

The tests in `internal/git` cover what a complete command cannot cause
reliably: a git command that collides with another process, and one that is
stopped. They put a program in `PATH` that fails or waits, and then runs the
real git. They also cover the environment that git gets, and a hook that
fails.

The picker is tested with a function that replaces the terminal. The drawing
on a real terminal has no automated test.

## Dependencies

| Module                              | Used for                         |
| ----------------------------------- | -------------------------------- |
| `github.com/spf13/cobra`            | Commands, options, completions   |
| `github.com/BurntSushi/toml`        | Reading and writing TOML files   |
| `github.com/ktr0731/go-fuzzyfinder` | The picker of `soto switch`      |
| `golang.org/x/term`                 | Detecting a terminal             |

`.golangci.yml` lists the packages that each package of soto can import. A new
module therefore needs an entry there and in this table.

## Releases

Run `mise run release patch|minor|major` on `main` to publish a release. The
task refuses a dirty worktree, computes the next version tag from the existing
tags with `svu`, runs `mise run check`, and pushes an annotated tag such as
`v0.2.0`.

The workflow `.github/workflows/release.yml` runs for every pushed `v*` tag:

1. It runs `mise run check`.
2. GoReleaser builds soto for macOS and Linux on amd64 and arm64, with the
   version in `internal/cli.version`, and publishes the archives and their
   checksums as a GitHub Release. `.goreleaser.yaml` configures it.
3. It updates `Formula/soto.rb` in `jcyamacho/homebrew-tap` to the source
   archive of the tag. The formula builds soto from source with Go.

The last step has two requirements. The repository needs a `TAP_GITHUB_TOKEN`
secret with write access to `jcyamacho/homebrew-tap`, and the tap must already
contain `Formula/soto.rb`.

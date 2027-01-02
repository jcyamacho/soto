# Development

This document explains how to check, test, and release soto, and how to change
its website.
[Architecture](architecture.md) describes how the code is organized.

## Checks

`mise.toml` pins the versions of Go, golangci-lint, svu, and Bun, and defines the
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

`mise run vuln` looks for known vulnerabilities in the code that soto uses, with
`govulncheck`. It is not part of `mise run check`, because it needs the network
and can fail without a change in this repository.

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
differs between them. The workflow also runs `mise run vuln` and, for the
[website](#website), `mise run site:check`, both on Linux only.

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

The tests in `internal/picker` send keys and results to the picker, and check the
chosen entry and the text of the screen. The tests in `internal/cli` replace the
picker with a function, and check the entries and their descriptions. The drawing
on a real terminal has no automated test.

The tests of color and of the progress line check the bytes that soto writes.
After a change to the progress line, also check on a real terminal that a
password prompt of SSH stays readable while the line is visible.

## Dependencies

| Module                            | Used for                              |
| --------------------------------- | ------------------------------------- |
| `github.com/spf13/cobra`          | Commands, options, completions        |
| `github.com/BurntSushi/toml`      | Reading and writing TOML files        |
| `charm.land/bubbletea/v2`         | Keys and drawing of the picker        |
| `charm.land/bubbles/v2`           | The filter field of the picker        |
| `github.com/charmbracelet/x/ansi` | Width and style of text in the picker |
| `github.com/sahilm/fuzzy`         | The filter of the picker              |
| `golang.org/x/term`               | Detecting a terminal                  |

`.golangci.yml` lists the packages that each package of soto can import. A new
module therefore needs an entry there and in this table.

## Website

The directory `site` contains the website, which
[VitePress](https://vitepress.dev) generates from the Markdown files of the
repository.
([0022](decisions/0022-publish-the-documentation-as-a-website-from-this-repository-with-vitepress.md))

```sh
mise run site:dev      # serve it locally, and reload it on each change
mise run site:fmt      # format its code
mise run site:check    # check the format and the types, and build it
```

Run `mise run site:check` after a change to `README.md`, `docs/`, or `site/`.
`mise run check` does not check the website.

- **Pages.** `README.md` is the guide, and each file in `docs/` is a page.
  `site/.vitepress/pages.ts` maps the files to their pages. Add a new document
  to the sidebar in `site/.vitepress/config.ts`. The sidebar lists new decision
  records on its own.
- **Links.** Write a link between documents as a relative path, so that it works
  on GitHub. The build changes it to the address of the page, or to GitHub when
  the file has no page. A link to a file that does not exist stops the build. The
  build does not check the part after `#`.
- **Home page.** `site/.vitepress/theme` contains the home page and the colors.
  The demo shows recorded output from `demo.ts`. Update that file when a command
  that it shows changes its output.
- **Language models.** The build also writes `llms.txt`, an index of the
  documentation, and the Markdown of each page next to its HTML.
- **Format and types.** `bun fmt` formats the files in `site`, with the options in
  `site/bunfig.toml`. `bun check` checks the types, also in the templates of the
  Vue components. TypeScript cannot read these components, so the package
  `@vue/content-mapper` translates them. `bun check` starts that package only
  with the option `--runExternalCode`.
- **Dependencies.** VitePress 1 depends on Vite 5, which has known
  vulnerabilities in its development server. `site/package.json` therefore
  replaces it with Vite 6.

The workflow `.github/workflows/site.yml` publishes the website to GitHub Pages
for every pushed `v*` tag, so that it describes the released version. To publish
a correction before the next release, run the workflow by hand on `main`. The
website then also describes the changes on `main` that are not released.

The repository needs these settings on GitHub:

- **Pages:** the source is "GitHub Actions". The workflow reads the address of
  the website from these settings, so a custom domain needs no change in the
  code.
- **Environments:** the environment `github-pages` allows deployments from
  `main` and from tags that match `v*`. By default, it allows only the default
  branch.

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

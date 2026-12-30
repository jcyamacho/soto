# Architecture

soto is written in Go and is distributed as one binary. It runs the `git`
program for every Git operation and requires Git 2.38 or later. It supports
macOS and Linux.

The only inputs of soto are the config directory, the workspace root on disk,
and what Git reports. soto stores nothing else.

## Packages

```text
main.go                  starts the command line and handles signals
internal/
  cli/                   commands, options, output, exit codes, shell code
  workspace/             project selection, layout, create, remove, list
  config/                config directory, settings files, registration
  git/                   one function for each git command that soto runs
```

Each package depends only on the packages below it in this list. The linter
enforces the import rules of `workspace`, `config`, and `git` with depguard.

### `internal/git`

`git.Repo` runs git in one directory. Each method runs one git command and
returns a typed result, for example `Worktrees`, `LsRemote`, `Fetch`,
`AddNewBranchWorktree`, and `MergeAddsNothing`. No other package builds a git
command line.

A failed command returns a `*git.Error` with the output that git wrote to
standard error. Commands that answer a question with exit code 1, such as
`git merge-base --is-ancestor`, return a boolean and no error.

### `internal/config`

`config.Load` finds the config directory and reads `config.toml`.
`Config.LoadProjects` reads every project directory and returns
`config.Projects`, sorted by id.

A project with an invalid configuration is part of the result. Its `Err` field
holds the reason, which names the file and the rule. `Projects.Get` returns
that error, so a command that needs the project fails, and `soto project list`
can still show it.

`Config.AddRepository` and `Config.AddGroup` register projects. They create
the project directory with `os.Mkdir`, which fails when the directory exists.
An existing project is therefore never overwritten.

### `internal/workspace`

This package holds the behavior of soto:

- `Select` picks the project from the `-p` option or from the current
  directory.
- `Remote` chooses the remote of a repository.
- `Dir` and `DirName` compute the workspace layout.
- `Find` and `List` find workspaces on disk. They compare the directories of
  the layout with the worktrees that Git reports.
- `PlanCreate` and `CreatePlan.Execute` implement `soto create`.
- `PlanRemove` and `RemovePlan.Execute` implement `soto remove`.
- `Target` and `Workspace.Exec` implement `soto exec`.

### `internal/cli`

This package defines the commands with the cobra library, reads options,
prints tables and paths, and maps errors to exit codes. It also contains the
shell functions, the setup script template, and the picker.

`cli.Run` takes everything from its surroundings through one `cli.Env` value:
the arguments, the output streams, the environment variables, the current
directory, the home directory, and the picker function. `cli.Main` builds that
value from the process. Tests build it themselves, so they run commands inside
the test process without changing global state.

## Check first, then act

`create` and `remove` have two phases, and the code separates them:

1. A `Plan` function runs every check and changes nothing. It returns a plan,
   or the list of every failed check.
2. The `Execute` method of the plan makes the changes and writes the report.

The check phase turns most failures into "nothing happened". The execute
phase does not undo its work when one repository fails. Both commands are
written so that a second run completes the first one: `create` reports an
existing worktree as `exists`, and `remove` skips a member worktree that is
already gone.

The check of `create` contacts the remote, so `PlanCreate` runs the check of
each member in its own goroutine and collects the results in member order.

## How soto uses Git

soto runs these git commands:

- Validate a branch name: `git check-ref-format --branch <name>`
- List worktrees: `git worktree list --porcelain -z`
- Find the common directory:
  `git rev-parse --path-format=absolute --git-common-dir`
- Ask the remote: `git ls-remote --symref <remote> HEAD refs/heads/<branch>`
- Ask a remote that reports no default branch whether it has any branch:
  `git ls-remote --heads <remote>`
- Fetch branches: `git fetch --quiet <remote> <branch>...`
- Read the recorded default branch:
  `git symbolic-ref refs/remotes/<remote>/HEAD`
- Record the default branch: `git remote set-head <remote> <branch>`
- Find the branch that is checked out: `git symbolic-ref HEAD`
- Add a worktree for a local branch: `git worktree add <dir> <branch>`
- Add a tracking branch:
  `git worktree add --no-track -b <branch> <dir> refs/remotes/<remote>/<branch>`,
  then
  `git branch --set-upstream-to=refs/remotes/<remote>/<branch> <branch>`
- Add a new branch: `git worktree add --no-track -b <branch> <dir> <commit>`
- Detect changes: `git status --porcelain --untracked-files=normal`
- Find the repositories of submodules: `git rev-parse --git-path modules`
- Remove a worktree: `git worktree remove [--force] <dir>`
- Test whether a branch is reachable:
  `git merge-base --is-ancestor <branch> <target>`
- Test whether two branches have a commit in common:
  `git merge-base <base> <branch>`
- Test whether a merge adds a change:
  `git merge-tree --write-tree <base> <branch>`
- Delete a branch: `git branch -D <branch>`

These details prevent errors that are easy to make:

- **The main worktree.** `git worktree list` lists the main worktree first.
  soto uses that entry to store the path of a repository project and to reject
  a linked worktree or a bare repository as a project path.
- **One request to the remote.** One `git ls-remote --symref` call returns the
  default branch of the remote and tells whether the branch and the base
  branch exist there. soto decides from this answer, and not from a
  remote-tracking ref that can be out of date.
- **A new branch starts at a commit.** The check step resolves the base ref to
  a commit, and the create step passes that commit to `git worktree add`. If
  the start point were a name that exists only on the remote, Git could check
  out that remote branch and not create the new branch.
- **Clones that fetch one branch.** A clone made with `--single-branch` or
  `--depth` fetches only its configured branches, so a fetch of another branch
  creates no `<remote>/<branch>` ref. When the ref is missing after the fetch,
  soto runs `git remote set-branches --add <remote> <branch>` and fetches
  again.
- **The default branch of the remote.** The local record is the ref
  `refs/remotes/<remote>/HEAD`, which can be missing or out of date. soto uses
  it only with `--no-fetch`, when the remote gives no answer or reports no
  default branch, and in `remove`, which never contacts the remote. `create` updates the record when
  the remote reports another default branch, so that `remove` can protect the
  base branch. Git does not always create the record, for example after
  `git remote add` and `git push`.
- **A remote that gives no answer.** A host behind a firewall or a VPN can
  leave `git ls-remote` waiting for minutes. soto stops it after 30 seconds,
  which leaves time to unlock an SSH key. A program that git started, such as
  `ssh`, can keep the output open after git ends, so soto waits at most one
  more second for the output.
- **Commands at the same time.** Git fails with `cannot lock ref` when another
  process updates the same remote-tracking ref during a fetch. soto tries a
  failed fetch again, up to three attempts in total. Git also fails at once
  when another process has the lock of the repository's config file. soto tries
  the commands that write that file for about one second. For the same reason,
  soto sets the upstream of a tracking branch in a separate command: with
  `git worktree add --track`, a locked file leaves a branch without an
  upstream.
- **A tag with the name of a branch.** Git prefers the tag when both have the
  same short name. soto passes full ref names, such as `refs/heads/main`, when
  it resolves the base branch.
- **Hidden untracked files.** The setting `status.showUntrackedFiles=no` hides
  untracked files from `git status`, and also from the check of
  `git worktree remove`, which then deletes them. soto overrides the setting
  when it looks for changes.
- **A branch merged by squash.** `git merge-tree --write-tree <base> <branch>`
  prints the tree that a merge would produce. If that tree equals the tree of
  `<base>`, the merge would add nothing, so the branch can be deleted. This
  command is the reason for the Git 2.38 requirement.
- **soto decides, Git deletes.** soto deletes a branch with `git branch -D`
  only after its own test passed. The `-d` option of Git cannot be used
  because it does not recognize a branch that was merged by squash.
- **Commands that only read.** soto sets `GIT_OPTIONAL_LOCKS=0` for git
  commands that only read. Without it, a read can take a lock in the
  repository and collide with another git command that the user runs.
- **Paths.** Git reports paths with resolved symbolic links. soto resolves
  symbolic links on both sides before it compares two paths.

## Command line

Exit codes come from one place, `cli.Run`:

- An error that cobra returns before the command function starts is an error
  of the command line, and gives exit code 2. A command function can also
  return a usage error explicitly, for example `switch` without a branch and
  without a terminal.
- A command that already wrote its report returns a marker error, and `Run`
  exits with code 1 without another message.
- Any other error is printed with the prefix `soto:` and gives exit code 1.

The shell integration is plain text. `soto shell init` prints a function for
the shell, followed by the completion script that cobra generates. The
completion script calls the hidden `soto __complete` command, which runs the
same project selection and workspace search as the other commands.

The picker of `soto switch` uses the go-fuzzyfinder library, which draws on
`/dev/tty`. `cli.Main` provides the picker only when standard input is a
terminal.

`soto --version` prints the version from the build information of Go. A
release build can set it with
`-ldflags "-X github.com/jcyamacho/soto/internal/cli.version=<version>"`.

## Dependencies

| Module                              | Used for                         |
| ----------------------------------- | -------------------------------- |
| `github.com/spf13/cobra`            | Commands, options, completions   |
| `github.com/BurntSushi/toml`        | Reading and writing TOML files   |
| `github.com/ktr0731/go-fuzzyfinder` | The picker of `soto switch`      |
| `golang.org/x/term`                 | Detecting a terminal             |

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
`depguard` for the import rules between packages, `usetesting` for the helpers
of the `testing` package, and the `gofmt` formatter.

The GitHub Actions workflow `.github/workflows/check.yml` runs
`mise run check` for every pull request to `main` and every push to `main`. It
runs on Linux and on macOS, because soto supports both and its path handling
differs between them.

## Releases

`mise run release patch|minor|major` refuses a dirty worktree, computes the
next version tag from the existing tags with `svu`, runs `mise run check`, and
pushes an annotated tag such as `v0.2.0`.

The workflow `.github/workflows/release.yml` runs for every pushed `v*` tag:

1. It runs `mise run check`.
2. GoReleaser builds soto for macOS and Linux on amd64 and arm64, with the
   version in `internal/cli.version`, and publishes the archives and their
   checksums as a GitHub Release. `.goreleaser.yaml` configures it.
3. It updates `Formula/soto.rb` in `jcyamacho/homebrew-tap` to the source
   archive of the tag, with the token in the `TAP_GITHUB_TOKEN` secret. The
   formula builds soto from source with Go.

## Tests

The tests in `internal/cli` run complete commands against real Git
repositories in temporary directories, with local bare repositories as
remotes. Each test builds its own home directory, config directory, and
workspace root, so the tests run in parallel. The test process points
`GIT_CONFIG_GLOBAL` to its own file, so the Git configuration of the user does
not affect the results.

The tests in `internal/config` cover the rules of the settings files.

The picker is tested with a function that replaces the terminal. The drawing
on a real terminal has no automated test.

## Design decisions

The design decisions are recorded in [decisions](decisions/), one record for
each decision, in the MADR 4.0.0 format:

1. [Model repositories and groups as one concept, the project](decisions/0001-model-repositories-and-groups-as-one-concept-the-project.md)
2. [Keep the configuration in a central directory with one directory per project](decisions/0002-keep-the-configuration-in-a-central-directory-with-one-directory-per-project.md)
3. [Register the repository automatically in `create`](decisions/0003-register-the-repository-automatically-in-create.md)
4. [Place all workspaces under one root](decisions/0004-place-all-workspaces-under-one-root.md)
5. [Derive all state from the layout and Git](decisions/0005-derive-all-state-from-the-layout-and-git.md)
6. [Link the shared files of a group project into its workspaces](decisions/0006-link-the-shared-files-of-a-group-project-into-its-workspaces.md)
7. [Resolve each member separately and let `create` run again](decisions/0007-resolve-each-member-separately-and-let-create-run-again.md)
8. [Check first, and do not undo a failed run](decisions/0008-check-first-and-do-not-undo-a-failed-run.md)
9. [Let `remove` decide about branches without a question](decisions/0009-let-remove-decide-about-branches-without-a-question.md)
10. [Run setup scripts only from the config directory](decisions/0010-run-setup-scripts-only-from-the-config-directory.md)
11. [Select the project with the `-p` option](decisions/0011-select-the-project-with-the-p-option.md)
12. [Change the directory with a shell function and a file](decisions/0012-change-the-directory-with-a-shell-function-and-a-file.md)
13. [Run any command in a workspace with `soto exec`](decisions/0013-run-any-command-in-a-workspace-with-soto-exec.md)
14. [Continue with the local state when the remote cannot be reached](decisions/0014-continue-with-the-local-state-when-the-remote-cannot-be-reached.md)

## Scope and known limitations

soto does not do these things:

- Merge, rebase, or push branches
- Clone repositories
- Nest a group project inside another group project
- Run a setup script for a group project, or a script stored in a repository
- Print structured output, such as JSON
- Use a bare repository as the source repository of a project
- Run on Windows

Known limitations:

- **Search tools and links.** Some search tools do not follow symbolic links
  when they search a directory. For example, ripgrep skips them by default. A
  linked `AGENTS.md` is readable by its path but can be absent from search
  results.
- **Projects whose path no longer exists.** Automatic registration can leave a
  project whose repository was later deleted. `soto project list` marks it as
  `missing`. soto does not delete it, because its directory can contain a
  setup script. To unregister the project, delete its directory.
- **Worktrees created by other tools.** soto recognizes such a worktree when
  it selects the project from the current directory. `list`, `switch`, and
  `remove` see only the workspace root. To bring the branch into soto, remove
  the worktree with `git worktree remove`, then run `soto create` with the
  same branch. soto reuses the local branch, so no commit is lost.
- **Git version.** soto does not check the version of Git. With a version
  before 2.38, some commands fail with the error message of Git.

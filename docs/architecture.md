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

Each package depends only on packages below it in this list, and `cli` does not
use `git` directly. The linter enforces these rules with depguard.

### `internal/git`

`git.Repo` runs git in one directory with one environment. Each method performs
one operation and returns a typed result, for example `Worktrees`, `LsRemote`,
`Fetch`, `AddNewBranchWorktree`, and `MergeAddsNothing`. No other package
builds a git command line.

A failed command returns a `*git.Error` with the output that git wrote to
standard error. Commands that answer a question with exit code 1, such as
`git merge-base --is-ancestor`, return a boolean and no error.

`Worktrees` and `CommonDir` tell whether a directory is a repository. Their
error matches `git.ErrNotRepository` when git ran and refused the directory.
When git could not run or was stopped, the error does not match, because it
says nothing about the directory.

### `internal/config`

`config.Open` finds the config directory, reads `config.toml`, and returns a
`config.Store`. `Store.Projects` reads every project directory and returns
`config.Projects`, which has two lists sorted by id:

- `Valid` has the projects that a command can use. A `config.Project` holds its
  repositories as `config.Repository` values: one for a repository project, or
  the members of a group project in their order. Code that receives a project
  therefore never looks up a member and never meets an invalid one.
- `Invalid` has an `InvalidProjectError` for each project that breaks a rule.
  The error names the file and the rule. `Projects.Get` returns it, so a
  command that needs the project fails, and `soto project list` can still show
  the project.

This package owns the layout of the config directory and the content of the
settings files. It does not inspect the source repositories, and it does not
know what the setup script of a project does.

The same function checks the members of a group when soto loads it and when
`Store.AddGroup` registers it.

`Store.AddRepository` and `Store.AddGroup` register projects. They write the
project directory in a temporary directory inside the config directory, and
then move it to its place with `os.Rename`. Another process therefore never
sees a project without its `project.toml`, and an interrupted registration
leaves no project. The move fails when the project directory exists, so an
existing project is never overwritten.

### `internal/workspace`

This package holds the behavior of soto. `Manager` holds the home directory and
the environment of git, and its methods are the operations that the commands
need:

- `SelectProject` picks the project from the `-p` option or from the current
  directory.
- `AddRepository` registers the repository that contains a directory.
  `SelectOrAddProject` does so only when no project has that repository, which
  is the automatic registration of `soto create`.
- `Find` and `List` find workspaces on disk. They compare the directories of
  the layout with the worktrees that Git reports. When `List` cannot read a
  project, it returns the workspaces of the others together with the error.
- `Statuses` and `ProjectStatuses` read the condition of workspaces and of
  projects. They run at the same time for several items, because each item needs
  its own git processes.
- `PlanCreate` and `CreatePlan.Execute` implement `soto create`.
- `PlanRemove` and `RemovePlan.Execute` implement `soto remove`.
- `Target` and `Workspace.Exec` implement `soto exec`.
- `Branches` lists the branches that the completions offer.

The function `AddSetupScript` creates a setup script from the template. The
template documents the `SOTO_*` variables, so it is in the same package as the
code that sets them.

The type `source` is a source repository together with the rules that choose
its remote and its base branch. `create` starts a new branch from that base, and
`remove` never deletes it, so both commands must use the same rule.

This package does not know the command line and formats no report:

- `Execute` and `Exec` report what happened in each repository as soon as it is
  known, and return an error that joins every failure. `create` reports to a
  `CreateReporter` and `remove` to a `RemoveReporter`. These interfaces have one
  method for each kind of event, and `cli` implements them.
- Every state and result is a typed constant, such as `State`, `WorktreeState`,
  `ProjectState`, `CreateAction`, and `BranchOutcome`. `cli` chooses the words
  for them.
- The checks of one repository or workspace return one error, which joins every
  failed check with `errors.Join`. A `CheckError` adds the id of the repository
  or the branch of the workspace to it.
- A failed check that an option or a command gets past has its own error type,
  such as `ForceError` or `BaseError`. Its message says what is wrong and names
  no option or command. The fields of the error have what `cli` needs to add
  that advice, for example the `ForceReason` of a `ForceError`.
- A `Runner` starts the programs of the user: setup scripts, the command of
  `soto exec`, and the editor. It holds their environment and streams.

### `internal/cli`

This package defines the commands with the cobra library, reads options,
prints tables, paths, and report lines, and maps errors to exit codes. It adds
the option or the command that gets past a failed check to the error message.
`hint.go` has all of this advice, and quotes the paths and branches in a command
for the shell. The package also contains the shell functions and the picker.

Each command has a struct with its options and two functions. The first one
defines the command line and stores the options in the struct. The second one
receives the struct and does the work, without access to cobra.

`cli.Run` takes everything from its surroundings through one `cli.Env` value:
the arguments, the streams, the environment, the current directory, the home
directory, and the picker function. `cli.Main` builds that value from the
process. Tests build it themselves, so they run commands inside the test
process without changing global state.

soto reads its own variables from `Env.Environ`, and gives the same environment
without `SOTO_CD_FILE` to every program that it starts, git included. Only the
search for the program itself uses the `PATH` of the process.

## Check first, then act

`create` and `remove` have two phases, and the code separates them:

1. A `Plan` method runs every check. It creates and deletes no worktree and no
   branch. It returns a plan, or one error that joins every failed check.
2. The `Execute` method of the plan makes the changes and reports the result
   of each repository. It returns an error when one of them failed.

The check phase turns most failures into "nothing happened". The execute
phase does not undo its work when one repository fails. Both commands are
written so that a second run completes the first one: `create` reports an
existing worktree as `exists`, and `remove` skips a member worktree that is
already gone. The exception is a setup script that failed: `create` runs it
again only with `--setup`.

The check of `create` contacts the remote, so `PlanCreate` runs the check of
each member in its own goroutine and collects the results in member order.

The code also separates reading from deciding. One function reads the facts
from Git and the disk, and another function without input or output decides
what they mean. For example, `branchFacts` reads the base branch and whether a
branch is merged, and `decideBranch` returns whether `remove` deletes the
branch. The rules that protect the work of the user are therefore each in one
place, and tests can cover every case without a repository.

## How soto uses Git

soto runs these git commands:

- Validate a branch name: `git check-ref-format --branch <name>`
- List worktrees: `git worktree list --porcelain -z`
- Find the common directory:
  `git rev-parse --path-format=absolute --git-common-dir`
- Ask the remote: `git ls-remote --symref <remote> HEAD refs/heads/<branch>`
- Ask a remote that reports no default branch whether it has any branch:
  `git ls-remote --heads <remote>`
- Fetch branches: `git fetch --quiet <remote> refs/heads/<branch>...`
- Read the recorded default branch:
  `git symbolic-ref refs/remotes/<remote>/HEAD`
- Record the default branch: `git remote set-head <remote> <branch>`
- Find the branch that is checked out: `git symbolic-ref HEAD`
- Add a worktree for a local branch: `git worktree add <dir> <branch>`
- Create a new branch, before the worktree is added:
  `git branch --no-track <branch> <commit>`
- Create a tracking branch, before the worktree is added:
  `git branch --no-track <branch> refs/remotes/<remote>/<branch>`, then
  `git branch --set-upstream-to=refs/remotes/<remote>/<branch> <branch>`
- Discard an interrupted worktree:
  `git worktree remove --force --force <dir>`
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
  a commit, and the create step passes that commit to `git branch`. The branch
  therefore starts at the commit that the check step saw, also when the base
  moves in the meantime.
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
  the commands that write that file for about one second. `git worktree add`
  fails when it reads the entry of a worktree that another process is adding.
  soto tries it up to three times, but only while the directory of the
  worktree is free. When the directory is in use, git added the worktree and
  failed later, for example in the `post-checkout` hook. Another attempt would
  then report that the directory exists and hide the real reason. soto creates the branch and sets its
  upstream in separate commands, because `git worktree add -b` and `--track`
  leave the branch behind when they fail, and a second attempt cannot create it
  again.
- **An interrupted git command.** When soto receives an interrupt or a
  termination signal, it sends `SIGTERM` to git and kills it after one more
  second. Git removes its lock files on `SIGTERM`, and cannot do so when it is
  killed at once. An interrupted `git worktree add` can leave a worktree with
  missing files that Git lists like a complete one, so soto deletes it.
- **A tag with the name of a branch.** Git prefers the tag when both have the
  same short name, in the repository and on the remote. soto passes full ref
  names, such as `refs/heads/main`, when it fetches a branch and when it
  resolves the base branch.
- **Branch names from the remote.** The remote chooses the name of its default
  branch, which can start with `-`. soto passes a full ref name or the option
  `--end-of-options`, so that Git never reads such a name as an option.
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

- A `usageError` is an error of the command line, and gives exit code 2. The
  checks of options and arguments return it, and a command function can return
  it too, for example `switch` without a branch and without a terminal.
- A command whose report already names the failures wraps its error in a
  `reportedError`, and a picker that the user left returns `ErrPickAborted`.
  `Run` then exits with code 1 without another message.
- Any other error is printed with the prefix `soto:` and gives exit code 1.
  `Run` prints each error that `errors.Join` composed on its own line. An
  error that wraps others must therefore use `%w` only once, because Go does
  not distinguish two `%w` from `errors.Join`.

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

`.golangci.yml` configures the linter. Besides the default linters and the
`gofmt` formatter, it enables these linters:

- `depguard` checks the import rules between packages.
- `errorlint` finds comparisons and type assertions that miss a wrapped error.
- `exhaustive` finds a `switch` that does not name every constant of a type. A
  new state therefore cannot get the text of another one by accident.
- `gocritic` and `revive` check style and common mistakes.
- `modernize` finds code that a newer Go feature makes simpler.
- `unparam` finds parameters and results that no caller needs.
- `usetesting` checks that tests use the helpers of the `testing` package.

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

The tests in `internal/workspace` cover the functions that only decide, with
one table of cases for each function: what `create` does in a repository, which
base branch it uses, what it fetches, and when `remove` keeps a worktree or a
branch. A new case of such a rule belongs there. The tests in `internal/cli`
then show that the commands read the facts correctly.

The tests in `internal/config` cover the rules of the settings files.

The tests in `internal/git` cover what a complete command cannot cause
reliably: a git command that collides with another process, and one that is
stopped. They put a program in `PATH` that fails or waits, and then runs the
real git. They also cover the environment that git gets, and a hook that
fails.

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
15. [Run a setup script again only on request](decisions/0015-run-a-setup-script-again-only-on-request.md)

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

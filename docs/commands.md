# Commands

A person and a coding agent get the same behavior from the same command line.
soto never asks for confirmation. It reports through its output and its exit
code. The only interactive screen is the picker of `soto switch`.

Every command accepts `--help`. `soto --version` prints the version.

## Output and exit codes

- Standard output contains only the result that another program can use: the
  workspace path for `create` and `switch`, the table for `list` and
  `project list`, the shell code for `shell init`, or the standard output of
  the command that `exec` runs. Paths are absolute.
- Standard error contains the report for each repository, warnings, error
  messages, the output of setup and teardown scripts, and the standard error
  of the command that `exec` runs.

| Exit code | Meaning                                                        |
| --------- | -------------------------------------------------------------- |
| 0         | The command completed for every repository                     |
| 1         | A check failed, or a repository, a script, or a command failed |
| 2         | The command line is invalid                                    |

`create`, `remove`, and `exec` write one report line for each repository:

```text
<project id>  <status>  <detail>
```

### On a terminal

soto adds color to standard output and to standard error, each one only when it
is a terminal. Color adds no information: the words of the result and of the
report are the same as in a pipe.

When one of these steps takes a moment, soto shows a temporary line on standard
error, and erases it before it writes anything else:

- The check step of `create`: `Checking api, web`
- Adding the worktree of one repository: `Creating api`
- Removing the worktree of one repository: `Removing api`

```text
⠹ Removing api
```

soto does not show the line while a setup or teardown script runs, because the
script can write to the same terminal.

`NO_COLOR` with any value turns color off. When `TERM` is `dumb` or is not set,
soto adds neither color nor the temporary line.
([0023](decisions/0023-add-color-and-progress-only-on-a-terminal.md))

## Safety rules

These rules apply to every command:

- soto deletes a branch with unmerged commits only with `--delete-branches`.
- soto never deletes a branch whose name is the name of the base branch.
- soto removes a worktree with uncommitted changes only with `--force`.
- soto removes only the worktrees of the workspaces that the user names. soto
  never removes a source repository.
- soto never removes a worktree that is locked in Git.
- soto never removes a workspace whose directory contains another worktree of one
  of its repositories.
- soto never replaces an existing file when it creates links.
- soto never changes or deletes an existing file in the config directory.
- soto runs only the setup and teardown scripts in the config directory and the
  commands that the user passes to `soto exec`. soto never runs a script that
  comes from a repository on its own.

## `soto create`

```text
soto create [-p <project>] [--base <ref>] [--no-fetch] [--setup | --no-setup]
            <branch>
```

Creates the workspace for `<branch>`, or completes it if part of it exists.
For a group project, soto processes every member.

When the branch of a repository project already has a workspace, soto uses it in
its current directory, also when another tool created it. With `--setup`, soto
then runs the setup script there.

### Step 1: check

soto creates no worktree and no branch in this step. It checks that `<branch>`
is a valid Git branch name. Then, for each repository, it checks all of these
conditions:

- The project path exists and is the main worktree of a Git repository.
- The fetch works. soto asks the remote whether the branch exists there and
  what the default branch is. Then it fetches the base branch and, if the
  remote has it, the branch.
- The remote has the branch that the `base` key names, when the repository
  needs a new branch and `--base` is not given.
- The destination directory is free, or it already is the worktree of the
  branch. A directory is free when it does not exist or is empty.
- The branch is not checked out in a worktree outside this workspace. For a
  repository project, this is the source repository or a workspace of a group.
- The base ref resolves to a commit, when the repository needs a new branch.

soto runs the checks of all members at the same time, so the fetches run in
parallel. If any check fails, soto creates nothing, reports every failed
check, and exits with code 1.

Without the `base` key, soto also records the default branch that the remote
reported in `refs/remotes/<remote>/HEAD`, as `git remote set-head` does.
`soto remove` reads that record.

Several `create` commands can run at the same time in one repository. When a
fetch, a change of the Git settings, or the creation of a worktree collides
with another process, soto tries it again.

#### Without a connection

When the remote cannot be reached, or gives no answer in 30 seconds, soto uses
the remote state that Git already has locally. `create` still succeeds, and
prints a warning for each repository whose new branch depends on that state:
the base can be out of date, and soto cannot see a branch that somebody else
pushed. If another check fails too, soto also reports the failed contact.

`--no-fetch` skips all contact with the remote. soto then uses the same local
state at once, and prints no warning.

#### The remote of a repository

soto uses the remote that the `remote` key names. Without the key, soto uses
`origin`, or the only remote when no remote is named `origin`. With several
remotes and no `origin`, `create` fails and asks for the key.

A repository uses no remote in these cases, and soto then works only with its
local branches:

- It has no remote, or no remote with the name in the `remote` key.
- The remote has no branch yet, for example before the first push. Without a
  connection, soto decides this from Git: the remote has no branch when Git
  has none of its branches locally.

### Step 2: create

For each repository, soto uses the first case that matches:

| Case                                      | Action                         | Reported as |
| ----------------------------------------- | ------------------------------ | ----------- |
| The worktree already exists on the branch | Nothing                        | `exists`    |
| A local branch with that name exists      | Add a worktree for it          | `reused`    |
| The remote has a branch with that name    | Create a local tracking branch | `tracked`   |
| The branch does not exist                 | Create it from the base        | `created`   |

If a repository fails in this step, soto continues with the other
repositories, reports the failed one as `failed`, and exits with code 1. soto
does not undo what it created. Running the same command again completes the
workspace.

When soto receives an interrupt or a termination signal while Git adds a
worktree, soto deletes the incomplete worktree and keeps its branch. The next
run then creates the worktree again and reports it as `reused`.

### The base of a new branch

soto uses the first of these that applies:

1. The `--base <ref>` option. `<ref>` is any ref that Git resolves to a commit
   in the repository, for example `origin/release`, a tag, a commit id, or a
   local branch. For a group project, the ref must resolve in every member
   that needs a new branch.
2. The `base` key of the project. It names the branch `<remote>/<base>`, or
   the local branch `<base>` in a repository that uses no remote.
3. `<remote>/<default>`, where `<default>` is the default branch of the
   remote. soto asks the remote for it. With `--no-fetch`, without a
   connection, or if the remote has no default branch, soto uses the default
   branch that Git recorded locally for the remote.
4. For a repository that uses no remote: the branch that is checked out in the
   source repository.

If none applies, the check step fails and tells the user to set `base` or to
pass `--base`. soto does not guess a branch name.

A new branch starts at the commit that the base resolved to in the check step.
It has no upstream until the user pushes it.

### Step 3: link and set up

For a group project, soto first creates the links for the
[linked files](configuration.md#linked-files-of-a-group-project). Then soto runs
the setup script of each repository whose worktree is new in this run, and after
them the setup script of the group project.

With `--setup`, soto runs the scripts also in the worktrees that already exist.
`--no-setup` skips all scripts.

When a script fails, soto reports `setup-failed`, keeps the worktree, and exits
with code 1. [Setup and teardown scripts](scripts.md) has the order, the
conditions, and how to run a failed script again.

### Result

When every repository and every script succeeded, soto prints the path of the
workspace directory and, with shell integration, changes to that directory.
Otherwise soto prints no path and does not change directory.

```console
$ soto create -p checkout promo-codes
api  created  promo-codes from origin/main
web  tracked  promo-codes from origin/promo-codes
/home/me/soto/checkout/checkout-promo-codes
```

## `soto switch`

```text
soto switch [-p <project>] [<branch>]
```

With `<branch>`, `switch` prints the workspace directory of that branch and,
with shell integration, changes to it. The command fails if the workspace does
not exist, and names the `create` command. It also fails when the branch of a
repository project is checked out in several worktrees, or when Git still lists
the workspace but its directory was deleted.

Without `<branch>`, `switch` opens an interactive picker. The picker lists
every workspace, and then the source repository of every repository project.
With `-p`, the picker lists only the entries of that project. When Git cannot
read a repository, soto writes the reason to standard error, and the picker lists
the workspaces of the other projects.

Each row shows the project, the branch, and the state of the workspace, as
[`soto list`](#soto-list) does. The row of a source repository shows the branch
that is checked out, and a state only when it is `dirty` or `unreadable`. A panel
next to the list describes the current entry:

- The branch that is checked out, the number of uncommitted changes and untracked
  files, and the directory
- For each worktree, the first 5 changes in the format of
  `git status --porcelain`, and the last 5 commits
- For a member of a group, whether its worktree is missing or is on another branch

When a name does not fit in its column, the picker replaces its middle with `…`.
The panel then starts with the full name of the project.

soto reads the entries after the picker opened, and a row shows `…` until Git
answers. A terminal with fewer than about 65 columns shows the list without the
panel.
([0024](decisions/0024-show-each-workspace-in-a-picker-built-with-bubble-tea.md))

| Key                          | Effect                                        |
| ---------------------------- | --------------------------------------------- |
| Text                         | Filters by project and workspace branch       |
| Up, Down, Page Up, Page Down | Changes the current entry                     |
| Enter                        | Changes to the directory of the current entry |
| Escape, Ctrl+C, Ctrl+D       | Leaves without a change                       |

While a filter is active, the first line shows how many entries match. The best
match becomes the current entry. When the user leaves, soto prints nothing and
exits with code 1.

soto draws the picker on the terminal device. Standard output still contains
only the destination path.

The picker needs a terminal. When standard input is not a terminal, `switch`
without `<branch>` fails with exit code 2. An agent or a script must therefore
pass the branch.

## `soto remove`

```text
soto remove [-p <project>] [--force] [--no-teardown]
            [--keep-branches | --delete-branches] <branch>...
```

Removes the workspaces of one or more branches of one project, also when another
tool created them.
([0025](decisions/0025-treat-every-worktree-of-a-registered-repository-as-a-workspace.md))

No option selects the workspaces. `soto list` shows which ones are
[merged](#merged-workspaces).
([0026](decisions/0026-show-merged-workspaces-and-remove-them-only-by-name.md))

### Step 1: check

soto changes nothing in this step. The command fails with code 1, and removes
nothing, in these cases:

- A workspace does not exist.
- The current directory is inside a workspace, and soto runs without
  [shell integration](#soto-shell-init). The error names a directory to change
  to and the project to pass.
- Git cannot read a repository of a workspace.
- The branch of a repository project is checked out in several worktrees, which
  Git allows only when it is forced. soto then does not choose one.
- A worktree of a workspace is locked with `git worktree lock`. The error shows
  the reason of the lock and the command that unlocks the worktree.
- The directory of a workspace contains a worktree of one of its repositories that
  does not belong to the workspace. Git can ignore that directory, and its
  changes would then be lost without a check.
- Git cannot read a worktree of a workspace, so soto does not know what would be
  lost.
- A worktree of a workspace has uncommitted changes or untracked files.
- The directory of a worktree was deleted, but Git still lists the
  worktree. soto then cannot check whether it had initialized submodules.
- A worktree of a workspace contains initialized submodules. Git deletes their
  repositories together with the worktree, so unpushed commits would be lost.
- A member worktree of a group workspace is on another branch than the
  workspace.
- The workspace directory of a group project contains files that soto did not
  create. soto created the member worktrees and the links to the entries of
  the `files` directory.

soto reports every failed check of every workspace.

`--force` allows removal in all cases except the first six. soto then does not
check the worktrees, and discards the changes, the submodules, and the other
files.

Git does not report ignored files as changes, so soto deletes them together with
the worktree.

### Step 2: tear down

For a group project, soto first runs the teardown script of the group project.
Then soto runs the teardown script of each repository in its worktree, before it
removes the first worktree. `--no-teardown` skips all of these scripts, and
`--force` does not.

When a script fails, soto reports `teardown-failed` and exits with code 1. soto
keeps the worktree and the branch of that repository, or the whole workspace
when the script of the group project failed. Running the same command again runs
the scripts again and completes the removal.

[Setup and teardown scripts](scripts.md) has the order and the conditions.

### Step 3: remove

soto removes each worktree with `git worktree remove`, removes the links, and
removes the workspace directory. soto also removes
`<workspace-root>/<project>` when it becomes empty, but keeps it when it is a
symbolic link. soto never removes the workspace root.

If a repository fails in this step, soto continues with the others, reports
the failure, and exits with code 1. The directory of a group workspace stays
when a member failed. Running the same command again completes the removal.

Without `--force`, a worktree also stays when it has new changes or untracked
files since the check, for example files that the teardown script created. The
directory of a group workspace also stays when it has new files, but soto has
already removed its worktrees. soto then no longer finds the workspace, so the
user must delete the directory.

#### From inside the workspace

With [shell integration](#soto-shell-init), `remove` can delete the workspace
that contains the current directory. The shell then changes to another
directory:

- From a worktree, to the source repository of that worktree
- From another place in a group workspace, to the workspace root

The shell changes directory only when its current directory no longer exists,
also when the command failed for another repository. Otherwise the shell stays
where it is.

soto does not know whether another shell or program uses the workspace.
([0021](decisions/0021-let-remove-delete-the-current-workspace-when-the-shell-can-leave-it.md))

### Branches

After soto removes a worktree, it deletes the local branch only when no change
would be lost. That is the case when one of these conditions is true:

- The tip of the branch is reachable from the base branch, or from the
  upstream of the branch.
- Merging the branch into the base branch would add no change.
  This condition detects a branch that was merged by squash or by rebase. In
  that case the commits differ, but the base branch already has their content.
  A branch that has no commit in common with the base branch never meets it.

In any other case soto keeps the branch.

The base branch here is `<remote>/<base>`, or the default branch that Git
recorded locally for the remote. `remove` does not contact the remote. It decides
from the remote state that Git already has locally, so it can keep a branch that
was merged on the remote after the last fetch.

In a repository that [uses no remote](#the-remote-of-a-repository), the base
branch is the local branch `<base>`. Without the `base` key, the base branch is
the branch that is checked out in the source repository. If the source
repository has a detached HEAD, there is no base branch, and soto checks only
the upstream. `remove` decides from what Git has locally whether the remote has
branches.

In a repository that uses a remote, the base branch is unknown when the
project has no `base` key and Git has no record of the default branch. This
can happen, for example, when no `create` reached the remote since the first
push. soto then keeps the branch, because it could be the base branch. To let
soto decide, set `base` or run `git remote set-head <remote> --auto`.

The options change this behavior:

- `--keep-branches` keeps every branch.
- `--delete-branches` deletes every branch, including branches with commits
  that exist nowhere else.

Three rules hold with every option:

- soto never deletes a branch whose name is the name of the base branch.
- soto never deletes a branch when the base branch is unknown.
- soto never deletes the branch of a member worktree that was on another
  branch than the workspace.

The report shows the decision for each repository:

| Detail                       | Meaning                                    |
| ---------------------------- | ------------------------------------------ |
| `branch deleted`             | soto deleted the local branch              |
| `branch kept`                | `--keep-branches` kept the branch          |
| `branch kept (unmerged)`     | Deleting the branch would lose changes     |
| `branch kept (base branch)`  | The branch has the name of the base branch |
| `branch kept (unknown base)` | soto does not know the base branch         |

```console
$ soto remove fix-login spike
api  removed  fix-login, branch deleted
api  removed  spike, branch kept (unmerged)
```

## `soto list`

```text
soto list [-p <project>]
```

Lists workspaces, sorted by project and then by branch. Without `-p`, the list
contains the workspaces of all valid projects, also the ones that another tool
created. [Concepts](concepts.md#which-worktrees-are-workspaces) defines which
worktrees are workspaces.

| Column  | Content                                                   |
| ------- | --------------------------------------------------------- |
| PROJECT | Project id                                                |
| BRANCH  | Branch name                                               |
| STATE   | `clean`, `merged`, `dirty`, `incomplete`, or `unreadable` |
| PATH    | Workspace directory                                       |

A workspace is `incomplete` when a member worktree or its directory is missing,
or when a member worktree is on another branch. Otherwise it is `dirty` when any
worktree has uncommitted changes or untracked files. It is `unreadable` when Git
cannot read one of its worktrees. A workspace without changes is `merged` when
its work is in the base branch, and `clean` otherwise.

When Git cannot read a repository, the list does not contain the workspaces of
the projects that use it. soto still lists the workspaces of the other projects.
In this case, and for an `unreadable` workspace, soto writes the reason to
standard error and exits with code 1. soto does the same when it cannot compare
a workspace with its base branch, and then shows the workspace as `clean`.

### Merged workspaces

soto compares the branch in each repository with the
[base branch](#branches):

- **No commits of its own:** the base branch itself once pointed to the tip of
  the branch. A new branch is in this case, also after the base branch received
  more commits.
- **Merged:** the base branch contains the tip in another way, such as through a
  merge commit, or merging the branch into the base branch would add no change.
  The second condition detects a squash and a rebase.
- **Unmerged:** any other case, and when the base branch is unknown.

A workspace is merged when it has no uncommitted changes, at least one of its
branches is merged, and every other branch is merged or has no commits of its
own. A group workspace therefore counts as merged also when the change did not
need every repository.

`list` does not contact the remote, so it shows a merge on the remote only after
the next fetch.

These cases give another answer than a user could expect:

- A branch that was merged by fast-forward is `clean`, because Git has the same
  history for it as for a new branch.
- A squashed branch is `clean` when the base branch later changed the same
  lines.
- A new workspace is `merged` when it starts from a branch that a merge commit
  already added to the base branch.

## `soto exec`

```text
soto exec [-p <project>] [<branch>] -- <command> [<arg>...]
```

Runs a command in every worktree of a workspace. Without `<branch>`, soto
uses the workspace that contains the current directory. When one workspace is
inside another, soto uses the inner one.

Everything after `--` is the command and its arguments. soto runs the program
directly, without a shell. To use shell syntax, run a shell, for example
`soto exec -- sh -c 'git add -A && git commit -m wip'`.

### Step 1: check

soto runs nothing in this step. The command fails with code 1, and runs
nothing, in these cases:

- The workspace does not exist.
- Without `<branch>`, the current directory is not inside a workspace of the
  project.
- A member worktree is missing, or is on another branch than the workspace.

### Step 2: run

soto runs the command in each worktree, with the worktree as the working
directory, one after another in the order of `members`. A failed command does
not stop the others. soto reports each repository as `ok`, or as `failed` with
the reason, and exits with code 1 when any command failed.

```console
$ soto exec -p checkout promo-codes -- git status --short
 M handler.go
api  ok
web  ok
```

The command receives no input. Its standard output goes to standard output of
soto, so `soto exec` works in a pipe. Its standard error goes to standard
error, together with the report lines.

The command gets the environment of soto, with these exceptions:

- soto removes `SOTO_CD_FILE`, which belongs to the shell function.
- soto removes the variables with which Git selects a repository, such as
  `GIT_DIR` and `GIT_INDEX_FILE`. Git sets them for a hook, and they would make
  a git command act on the repository of the hook.
- soto sets `PWD` to the worktree.

soto adds no `SOTO_*` variable, so any command works without knowing about soto. A
program that needs the project or the workspace reads them from Git in its
working directory.

When soto receives an interrupt or a termination signal, it sends `SIGTERM` to
the running command and waits up to 5 seconds for it to end. After that time
soto kills the command. soto starts no command for the members that remain.

## `soto project list`

Lists the registered projects.

| Column  | Content                                              |
| ------- | ---------------------------------------------------- |
| PROJECT | Project id                                           |
| FORM    | `repository` or `group`                              |
| SOURCE  | Path of the source repository, or the member ids     |
| STATE   | `ok`, `missing`, `unusable`, or `invalid`            |

A repository project whose path does not exist is `missing`. It is `unusable`
when the path exists but is not the main worktree of a Git repository that soto
can use, for example because Git refuses it or because the repository is bare. A
project with an invalid configuration is `invalid`. For `unusable` and
`invalid`, soto writes the reason to standard error. A group project does not
show the state of its members, because each one has its own row.

Automatic registration can leave a project whose repository was later deleted.
soto does not delete a `missing` project, because its directory can contain a
setup script. To unregister the project, delete its directory in the config
directory.

## `soto project add`

```text
soto project add [--id <id>] [<path>]
soto project add --id <id> --member <id> [--member <id>]...
```

The first form registers a repository project. `<path>` defaults to the
current directory, and `--id` defaults to the directory name of the
repository. soto stores the main worktree of the repository at `<path>`.

The second form registers a group project. Every member must be the id of a
registered repository project, and no member can appear twice. soto also creates
the empty directory `files` of the project, and prints its path. soto links the
files in it into every workspace of the group. See
[Linked files](configuration.md#linked-files-of-a-group-project).

`add` fails if the id exists.

## `soto project setup` and `soto project teardown`

```text
soto project setup [-p <project>]
soto project teardown [-p <project>]
```

Opens the setup script or the teardown script of a project in the editor named by
`$VISUAL` or `$EDITOR`. If the script does not exist, soto first creates it from
a template and makes it executable. A group project has its own templates. Each
template documents the `SOTO_*` variables and contains commented examples.

The editor setting is one shell command. It can contain options, such as
`code --wait`, and can start with variables, such as `NAME=value vim`.

The editor gets the environment of soto, without `SOTO_CD_FILE` and without the
variables with which Git selects a repository, such as `GIT_DIR`. When soto
receives an interrupt or a termination signal, it sends `SIGTERM` to the
editor and waits up to 5 seconds for it to end. After that time soto kills the
editor.

## `soto config`

Opens the config directory in the editor named by `$VISUAL` or `$EDITOR`. If the
directory does not exist, soto first creates it. soto creates no file in it.

The command does not read the settings files, so it also works when one of them
is invalid.

The editor must be able to open a directory, as Vim and Visual Studio Code can.
The editor setting, its environment, and an interrupt follow the same rules as
in [`soto project setup`](#soto-project-setup-and-soto-project-teardown).

## `soto shell init`

```text
soto shell init <zsh|bash|fish>
```

Prints shell code for the named shell. The user loads it from the startup file
of the shell:

```sh
eval "$(soto shell init zsh)"     # zsh, after compinit
eval "$(soto shell init bash)"    # bash
soto shell init fish | source     # fish
```

The code defines two things:

- A function named `soto` that runs the program and then changes directory
  when `create` or `switch` succeeds, or when `remove` deletes the current
  directory. A program cannot change the directory of the shell that started it,
  so this function is required for that behavior.
- Completions.

The function passes the path of a temporary file in the environment variable
`SOTO_CD_FILE`. When `create` or `switch` succeeds, or when `remove` deletes the
current directory, the program writes the destination directory to that file. The
function changes to that directory, deletes the file, and returns the exit code
of the program.

Completions offer:

- For `-p`: the project ids
- For `create`: the local and remote branches of the project that have no
  workspace. Remote branches are the ones that Git already knows locally.
- For `switch`, `remove`, and `exec`: the branches of the project that have a
  workspace

Without shell integration, every command still works, but `remove` refuses to
delete the workspace that contains the current directory. `create` and `switch`
print the destination path, so a script or an agent can run
`cd "$(soto create fix-login)"`.

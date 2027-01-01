# Configuration

soto reads its configuration from plain files in one directory. It has no
database and no state file.

## Config directory

soto uses the first of these locations that is set:

1. `$SOTO_CONFIG_DIR`
2. `$XDG_CONFIG_HOME/soto`
3. `~/.config/soto`

The value of either variable must be an absolute path or start with `~`. Any
other value is an error.

```text
~/.config/soto/
  config.toml              optional global settings
  projects/
    api/
      project.toml         path = "~/code/api"
      setup                optional setup script
      teardown             optional teardown script
    checkout/
      project.toml         members = ["api", "web"]
      setup                optional setup script of the group
      teardown             optional teardown script of the group
      files/
        AGENTS.md          linked into every workspace of "checkout"
```

The name of a project directory is the project id. The file system therefore
guarantees that ids are unique.

soto creates files in this directory in two cases: when it registers a
project, and when `soto project setup` or `soto project teardown` creates a
missing script. soto never changes or deletes an existing file. To change a
project, edit its files. To unregister a project, delete its directory.

`soto config` opens the directory in an editor, also when a settings file is
invalid. If the directory does not exist, the command creates it empty.

Because the directory contains only plain files, a user can keep it under
version control.

## `config.toml`

| Key              | Default  | Meaning                             |
| ---------------- | -------- | ----------------------------------- |
| `workspace_root` | `~/soto` | Directory that holds all workspaces |

The environment variable `SOTO_WORKSPACE_ROOT` overrides `workspace_root`. Any
unknown key is an error, and every command that reads the configuration fails
until the file is correct.

## `project.toml`

A repository project:

```toml
path = "~/code/api"

# Optional
remote = "origin"           # remote that soto fetches from. Default: see below
base = "main"               # base for new branches. Default: remote's default
workspace_root = "~/work"   # where soto creates the workspaces of this project
```

A group project:

```toml
members = ["api", "web"]

# Optional
workspace_root = "~/work"   # where soto creates the workspaces of this project
```

Rules:

- A project has `path` or `members`, and never both.
- `path` is the location of the existing repository. It must be the main
  worktree of the repository. A linked worktree and a bare repository are not
  accepted. soto checks this when a command uses the repository.
- `workspace_root` replaces the global workspace root for that project only.
- `path` and `workspace_root` must be absolute or start with `~`. A relative
  path is an error.
- `remote` is the name of a remote of the repository. Without it, soto uses
  `origin`, or the only remote when no remote is named `origin`. With several
  remotes and no `origin`, `soto create` fails and asks for this key.
- `base` is the name of a branch on the remote, without the remote name.
  Without it, a new branch starts from the default branch of the remote. In a
  repository that [uses no remote](commands.md#the-remote-of-a-repository),
  `base` is the name of a local branch, and its default is the branch that is checked out in the
  source repository. `soto create` fails when it needs the base and the remote
  no longer has that branch.
- `members` must contain at least one id, and no id twice. The order of
  `members` is the order in which soto processes the repositories.
- Every member must be the id of a registered repository project.
- A group project accepts only `members` and `workspace_root`.
- The key `url` is reserved. soto accepts it in a repository project and
  ignores it.
- Any other unknown key is an error.

### Invalid configuration

A project is invalid when its directory name is not a valid id, when its
`project.toml` is missing or breaks a rule above, or when a member is not a
registered repository project or is itself invalid.

A command that needs an invalid project fails with exit code 1, and names the
file and the rule. `soto project list` still runs and marks the project as
`invalid`. `soto list` without `-p` skips invalid projects.

## Setup script

A repository project can have a setup script. The script is an executable file
named exactly `setup`, with no extension, in the project directory. soto runs
it after soto creates a new worktree of that project.

The file has no extension because the script can be written in any language.
The first line of the script names the interpreter:

```sh
#!/bin/sh
[ -e .env ] || ln -s "$SOTO_SOURCE/.env" .env
npm ci
```

soto runs the script with the new worktree as the working directory. The
script gets the environment of soto, except `SOTO_CD_FILE`, which belongs to
the shell function, and `PWD`, which soto sets to the worktree. soto adds
these environment variables:

| Variable         | Value                         |
| ---------------- | ----------------------------- |
| `SOTO_PROJECT`   | Id of the repository project  |
| `SOTO_BRANCH`    | Branch of the workspace       |
| `SOTO_SOURCE`    | Path of the source repository |
| `SOTO_WORKTREE`  | Path of the new worktree      |
| `SOTO_WORKSPACE` | Path of the workspace         |

For a workspace of a repository project, `SOTO_WORKSPACE` equals
`SOTO_WORKTREE`. For a workspace of a group project, `SOTO_WORKSPACE` is the
directory that contains the member worktrees.

More rules:

- soto sends the output of the script to standard error, because standard
  output of soto carries only the workspace path.
- The script receives no input.
- When soto receives an interrupt or a termination signal, it sends `SIGTERM`
  to the running script and waits up to 5 seconds for it to end. After that
  time soto kills the script.
- If the file exists and is not executable, soto does not run it and reports
  `setup-failed` for that repository.
- `soto create` runs the script only in a worktree that it creates in the same
  run. With `--setup`, it runs the script also in a worktree that exists, for
  example after the script failed or changed. Write each step so that it also
  works in a worktree that is already set up.
- In a workspace of a group project, soto runs the script of each member, one
  after another, in the order of `members`. The group project can also have
  [its own script](#scripts-of-a-group-project).

soto runs setup scripts only from the config directory. soto never runs a
script that comes from a repository on its own, so pulling or cloning code
cannot change what soto executes.

`soto project setup` creates the script from a template with common steps, such
as linking ignored files and installing dependencies, and opens it in an
editor.

## Teardown script

A repository project can have a teardown script. It undoes what the setup
script left outside the worktree, such as running containers, a server, or a
database. The script is an executable file named exactly `teardown` in the
project directory, next to `setup`.

`soto remove` runs it in each worktree of that project before it deletes the
worktree, so the script can still use the files in it. For example, this script
deletes a database that the setup script created for the branch:

```sh
#!/bin/sh
dropdb --if-exists "$SOTO_PROJECT-$SOTO_BRANCH"
```

The script gets the same environment and the same `SOTO_*` variables as the
setup script. The rules about its output, its input, and an interrupt are the
same too.

More rules:

- When the script fails or is not executable, soto keeps the worktree and its
  branch, and reports `teardown-failed` for that repository. Run `soto remove`
  again to repeat the script, or pass `--no-teardown` to remove the worktree
  without it.
- soto does not know whether the setup script ran. Write each step so that it
  also works in a worktree that was never set up, or that is already partly
  cleaned up.
- Do not create files in the worktree. Git refuses to remove a worktree with
  untracked files.
- In a workspace of a group project, soto runs the script of each member, one
  after another, in the opposite order of `members`. The group project can also
  have [its own script](#scripts-of-a-group-project).
- soto does not run the script when the user deletes the worktree without soto.

soto runs teardown scripts only from the config directory, like setup scripts.

`soto project teardown` creates the script from a template with common steps,
such as stopping containers and deleting a database, and opens it in an editor.

## Scripts of a group project

A group project can have its own `setup` and `teardown` in its project
directory. They are for steps that belong to no single member, such as starting
one set of containers that every member uses. soto still runs the scripts of the
members.

Each script runs once for the whole workspace, with the workspace directory as
the working directory. For example, this setup script makes the package in `api`
a dependency of `web`:

```sh
#!/bin/sh
cd web
npm install --no-save ../api
```

The scripts follow the rules of the setup script and the teardown script of a
repository project, with these differences:

| Rule      | Setup                             | Teardown                           |
| --------- | --------------------------------- | ---------------------------------- |
| Order     | After the scripts of all members  | Before the scripts of all members  |
| Runs when | `create` added a worktree         | `remove` found no failed check     |
| Repeat    | `soto create --setup`             | `soto remove`                      |
| Failure   | soto reports `setup-failed`       | soto keeps the whole workspace     |

- The scripts get `SOTO_PROJECT`, which is the id of the group project,
  `SOTO_BRANCH`, and `SOTO_WORKSPACE`. soto does not set `SOTO_SOURCE` and
  `SOTO_WORKTREE`, because a group has several repositories.
- soto does not run the setup script when it could not add the worktree of a
  member, or when the setup script of a member failed in the same run.
- soto does not know whether the setup script of a member failed in an earlier
  run. When `create` then adds another member, the setup script of the group
  runs although the first member is not ready.
- The teardown script can run when some members are already gone, because an
  earlier `soto remove` stopped before the end.

Do not create files directly in the workspace directory. `soto remove` refuses
to delete files that soto did not create, and `--force` also discards
uncommitted changes. Use one of these places instead:

- For a file that is the same in every workspace, use the
  [linked files](#linked-files-of-a-group-project).
- For a generated file, use a path inside a member that Git ignores.

`soto project setup` and `soto project teardown` create these scripts from their
own templates.

## Linked files of a group project

A group project can have a directory named `files` in its project directory.
When soto creates or completes a workspace of the group project, it creates a
symbolic link in the workspace directory for every entry directly inside
`files`. An entry that is a directory is linked as one directory.

The typical use is an `AGENTS.md` file that explains how the member
repositories relate. Because the workspace contains a link and not a copy, an
edit made in any workspace changes the one file in the `files` directory.

soto never replaces an existing file. If the destination exists and is not
that link, soto leaves it unchanged and prints a warning.

soto does not use a `files` directory in a repository project. A link inside a
worktree would appear to Git as an untracked file. Use the setup script for
that case.

## Environment variables

| Variable              | Used for                                                     |
| --------------------- | ------------------------------------------------------------ |
| `SOTO_CONFIG_DIR`     | Location of the config directory                             |
| `XDG_CONFIG_HOME`     | Parent of the default config directory                       |
| `SOTO_WORKSPACE_ROOT` | Overrides `workspace_root` of `config.toml`                  |
| `SOTO_CD_FILE`        | File that receives the destination directory                 |
| `VISUAL`, `EDITOR`    | Editor of `soto config` and `soto project setup`, `teardown` |

The shell function sets `SOTO_CD_FILE`. See
[Commands](commands.md#soto-shell-init).

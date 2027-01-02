# Setup and teardown scripts

A new worktree has only the files that are in Git. A setup script prepares it,
for example by installing dependencies. A teardown script undoes what the setup
script left outside the worktree. Both are optional.

This document owns the rules of these scripts: when they run, what they
receive, and what happens when they fail.

- The [setup script](#setup-script) and the
  [teardown script](#teardown-script) of a repository project run in one
  worktree.
- The [scripts of a group project](#scripts-of-a-group-project) run once for
  the whole workspace.

soto runs these scripts only from the
[config directory](configuration.md#config-directory). soto never runs a script
that comes from a repository on its own, so pulling or cloning code cannot
change what soto executes.

## Rules for every script

A script is an executable file named exactly `setup` or `teardown`, in the
project directory. The file has no extension because the script can be written
in any language. The first line of the script names the interpreter.

`soto project setup` and `soto project teardown` create the script from a
template and open it in an editor. The templates contain common steps, such as
linking ignored files, installing dependencies, stopping containers, and
deleting a database. A group project has its own templates.

The script gets the environment of soto, with these exceptions:

- soto removes `SOTO_CD_FILE`, which belongs to the shell function.
- soto removes the variables with which Git selects a repository, such as
  `GIT_DIR` and `GIT_INDEX_FILE`. Git sets them for a hook, and they would make
  a git command in the script act on the repository of the hook.
- soto sets `PWD` to the working directory of the script.
- soto adds these variables:

| Variable         | Value                         | Set for a group script |
| ---------------- | ----------------------------- | ---------------------- |
| `SOTO_PROJECT`   | Id of the project             | Yes                    |
| `SOTO_BRANCH`    | Branch of the workspace       | Yes                    |
| `SOTO_WORKSPACE` | Path of the workspace         | Yes                    |
| `SOTO_SOURCE`    | Path of the source repository | No                     |
| `SOTO_WORKTREE`  | Path of the worktree          | No                     |

For a workspace of a repository project, `SOTO_WORKSPACE` equals
`SOTO_WORKTREE`. For a workspace of a group project, `SOTO_WORKSPACE` is the
directory that contains the member worktrees. In the script of a member,
`SOTO_PROJECT` is the id of the member.

More rules:

- soto sends the output of the script to standard error, because standard
  output of soto carries only the result of the command.
- The script receives no input.
- When soto receives an interrupt or a termination signal, it sends `SIGTERM`
  to the running script and waits up to 5 seconds for it to end. After that
  time soto kills the script.
- A script fails when it exits with an error. If the file exists and is not
  executable, soto does not run it and treats it as failed.

## Setup script

`soto create` runs the setup script of a repository project with the new
worktree as the working directory:

```sh
#!/bin/sh
[ -e .env ] || ln -s "$SOTO_SOURCE/.env" .env
npm ci
```

**When it runs.** soto runs the script only in a worktree that it creates in
the same run. With `--setup`, soto runs it also in a worktree that exists, for
example after the script failed or changed, or when another tool created the
worktree. `--no-setup` skips it. Write each
step so that it also works in a worktree that is already set up.

**Order.** In a workspace of a group project, soto runs the script of each
member, one after another, in the order of `members`. The group project can also
have [its own script](#scripts-of-a-group-project).

**Failure.** soto reports `setup-failed` for the repository, continues with the
scripts of the other members, and exits with code 1. The worktree stays. The
next `soto create` reports it as `exists` and does not run the script. To run it
again, use `soto create --setup <branch>`. The report of the failure contains
that command.

## Teardown script

`soto remove` runs the teardown script of a repository project in each worktree
of that project before it deletes the worktree, so the script can still use the
files in it. The script undoes what the setup script left outside the worktree,
such as running containers, a server, or a database. For example, this script
deletes a database that the setup script created for the branch:

```sh
#!/bin/sh
dropdb --if-exists "$SOTO_PROJECT-$SOTO_BRANCH"
```

**When it runs.** soto runs the script after all checks of `soto remove`
passed. `--no-teardown` skips it, and `--force` does not. soto does not run the
script when the directory of the worktree was deleted, because the script has no
place to run. It also does not run when the user deletes the worktree without
soto.

**Order.** In a workspace of a group project, soto runs the script of each
member, one after another, in the opposite order of `members`, before it removes
the first worktree. The group project can also have
[its own script](#scripts-of-a-group-project).

**Failure.** soto reports `teardown-failed` for the repository, keeps its
worktree and its branch, continues with the other repositories, and exits with
code 1. Run `soto remove` again to repeat the scripts and complete the removal,
or pass `--no-teardown` to remove the worktree without them.

Two rules apply to the steps of the script:

- soto does not know whether the setup script ran. Write each step so that it
  also works in a worktree that was never set up, or that is already partly
  cleaned up.
- Do not create files in the worktree. Git refuses to remove a worktree with
  untracked files.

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

| Rule      | Setup                            | Teardown                          |
| --------- | -------------------------------- | --------------------------------- |
| Order     | After the scripts of all members | Before the scripts of all members |
| Runs when | `create` added a worktree        | `remove` found no failed check    |
| Repeat    | `soto create --setup`            | `soto remove`                     |
| Failure   | soto reports `setup-failed`      | soto keeps the whole workspace    |

- soto does not set `SOTO_SOURCE` and `SOTO_WORKTREE`, because a group has
  several repositories.
- soto does not run the setup script when it could not add the worktree of a
  member, or when the setup script of a member failed in the same run.
- soto does not know whether the setup script of a member failed in an earlier
  run. When `create` then adds another member, the setup script of the group
  runs although the first member is not ready.
- When the teardown script fails, soto runs no other script in that workspace
  and removes nothing from it. soto continues with the next workspace.
- The teardown script can run when some members are already gone, because an
  earlier `soto remove` stopped before the end.

Do not create files directly in the workspace directory. `soto remove` refuses
to delete files that soto did not create, and `--force` also discards
uncommitted changes. Use one of these places instead:

- For a file that is the same in every workspace, use the
  [linked files](configuration.md#linked-files-of-a-group-project).
- For a generated file, use a path inside a member that Git ignores.

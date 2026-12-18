---
status: accepted
date: 2026-12-18
---

# Run any command in a workspace with `soto exec`

## Context and Problem Statement

Work on a branch needs the same task in every worktree of its workspace, such
as running the tests, checking the status, or committing. In a group project
the user would repeat the task in each member by hand. soto already knows the
workspace of a branch and the worktree of each member. How does soto let the
user run a task in every member of a workspace?

## Decision Drivers

* soto stays a manager of worktrees and does not own the tasks themselves.
* A command written for Git works the same with and without soto.
* In a group project, one command runs in every member.

## Considered Options

* A built-in command for each task, such as `soto commit`
* Named scripts in the config directory that receive `SOTO_*` variables
* Any command after `--`, without `SOTO_*` variables

## Decision Outcome

Chosen option: "Any command after `--`, without `SOTO_*` variables", because
the command does the work and needs no context from soto, so a command written
for Git works the same with and without soto.

### Consequences

* Good, because any task runs in every member with one command and one report
  line for each repository.
* Good, because soto removes `SOTO_CD_FILE` from the environment of the
  command, so the command cannot change the directory of the shell.
* Bad, because a member can succeed before another fails; running the command
  again is the recovery, as for `create` and `remove`.
* Bad, because the command receives no input, so an interactive command such
  as `git commit -e` cannot open an editor.

### Confirmation

Tests run `soto exec` against real Git repositories and check that the
command runs in every member, that it gets no `SOTO_*` variables, and that
nothing runs when the workspace is incomplete.

## Pros and Cons of the Options

### A built-in command for each task, such as `soto commit`

* Good, because soto could check every member before it changes any of them.
* Bad, because soto would own the rules of each task, which are outside the
  management of worktrees, and every new task would need a new command.

### Named scripts in the config directory that receive `SOTO_*` variables

* Good, because a script gets the project, the branch, and the workspace from
  soto.
* Bad, because a script written for soto does not work without it.

### Any command after `--`, without `SOTO_*` variables

* Good, because any program works, and the user keeps it anywhere.
* Bad, because a command that needs the project or the workspace must read it
  from Git.

## More Information

Only scripts in the config directory, such as the setup script, get the
context of soto through `SOTO_*` variables.

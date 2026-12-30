---
status: accepted
date: 2026-12-30
---

# Run a setup script again only on request

## Context and Problem Statement

`create` runs the setup script of a repository in each worktree that it adds.
The script can fail, for example when it downloads dependencies and the
network is down. The worktree then exists without its preparation, and a
second `create` finds nothing to add. The user can also change the script and
want its result in a worktree that already exists. When does soto run a setup
script in an existing worktree?

## Considered Options

* Only on request, with an option of `create`
* Automatically after a failure, with a record of the failed scripts
* In every `create`

## Decision Outcome

Chosen option: "Only on request, with an option of `create`", because only the
user knows whether a worktree still needs its setup, and soto does not have to
keep a record.

### Consequences

* Good, because the user can repeat a failed setup, or apply a changed script,
  without removing the workspace.
* Good, because `create` never runs a script by surprise in a worktree that
  contains work.
* Bad, because a second `create` without the option succeeds although the setup
  of the worktree failed before.
* Bad, because in a group workspace the option runs the script of every member
  again, also where it succeeded. A script must therefore work in a worktree
  that is already set up.

## Pros and Cons of the Options

### Only on request, with an option of `create`

* Good, because the message about the failed script can name the command that
  repeats it.
* Bad, because the user has to know the option.

### Automatically after a failure, with a record of the failed scripts

* Good, because a second `create` completes the setup like the rest of the
  workspace.
* Bad, because the record can be wrong after the user runs the missing steps by
  hand.

### In every `create`

* Good, because it needs no option and no record.
* Bad, because every `create` for an existing workspace becomes slow, and a
  script that copies files can overwrite the changes of the user.

## More Information

* [Derive all state from the layout and Git](0005-derive-all-state-from-the-layout-and-git.md)
  gives the reason why soto keeps no record of its own.
* [Check first, and do not undo a failed run](0008-check-first-and-do-not-undo-a-failed-run.md)
  describes how a second run completes the other steps.

---
status: accepted
date: 2027-01-01
---

# Let `remove` delete the current workspace when the shell can leave it

## Context and Problem Statement

A user often finishes the work of a branch in its workspace and wants to remove
that workspace from there. When `remove` deletes the current directory of a
shell, the shell stays in a directory that does not exist, and most of the next
commands fail. A program cannot change the directory of the shell that started
it. With shell integration, a shell function can do it after the program ends.
What does `remove` do when the current directory is inside a workspace that it
must delete?

## Decision Drivers

* The caller never stays in a directory that soto deleted.
* The user can remove the current workspace with one command.
* The checks that protect uncommitted work stay the same.

## Considered Options

* Delete it only when the shell function can leave it
* Always refuse
* Always delete it, and print the directory to change to

## Decision Outcome

Chosen option: "Delete it only when the shell function can leave it", because it
is the only option that needs one command and never leaves the caller in a
deleted directory.

With shell integration, `remove` runs its other checks as usual, deletes the
workspace, and gives the shell function a directory to change to:

* **Inside a worktree:** the source repository of that worktree.
* **Elsewhere in a group workspace:** the workspace root, because a group
  project has no source repository of its own and soto never deletes the root.

The shell changes directory only when its current directory no longer exists. It
therefore stays in a worktree that `remove` kept, for example after a failed
teardown script. It also leaves a worktree that was deleted when another
repository of the group failed.

Without shell integration, `remove` refuses, and the error names the directory
to change to and the project to pass. `--force` does not change this, because
it discards files and cannot move the caller.

### Consequences

* Good, because the user can finish a branch without leaving its directory
  first.
* Good, because `remove --merged` no longer fails only because the user is in a
  merged workspace.
* Bad, because the same command line succeeds with shell integration and fails
  without it.
* Bad, because soto knows only the directory of the shell that started it.
  Another shell or program in the workspace stays in a deleted directory.

### Confirmation

Tests will run `remove` inside a workspace against real Git repositories and
check that:

* With shell integration, the workspace is deleted, and the destination is the
  source repository or the workspace root.
* Without shell integration, nothing is deleted, also with `--force`.
* There is no destination when the current directory still exists.
* Uncommitted changes still stop the removal.

The shell function will be run in a real shell, because the tests do not run it.

## Pros and Cons of the Options

### Delete it only when the shell function can leave it

* Good, because it uses the mechanism that `create` and `switch` already use to
  change the directory of the shell.
* Bad, because the result depends on how soto was started.

### Always refuse

* Good, because the behavior is the same for every caller.
* Bad, because the user must run another command first, although soto knows a
  directory that is safe to change to.

### Always delete it, and print the directory to change to

* Good, because the behavior is the same for every caller.
* Bad, because a script or an agent that does not read the output stays in a
  deleted directory.

## More Information

* [Change the directory with a shell function and a file](0012-change-the-directory-with-a-shell-function-and-a-file.md)
  describes how soto changes the directory of the shell.
* [Check first, and do not undo a failed run](0008-check-first-and-do-not-undo-a-failed-run.md)
  gives the reason why a removal can delete only some of the worktrees.

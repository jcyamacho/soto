# Product

This document says what soto is for, which principles it keeps, and what it
leaves to other tools. Read it before you propose a new command or option.

## Why soto exists

A directory can have only one branch checked out. To work on several branches
at the same time, a person or a coding agent needs one directory for each
branch. `git worktree` creates these directories, but leaves this work to the
user:

- Choose a path for each worktree, and find it again.
- Fetch the right base before a new branch starts.
- Install dependencies and link the files that Git ignores.
- Repeat all of this in every repository that a change covers.
- Stop the services that belong to a worktree before it is deleted.
- Know whether a worktree and its branch can be deleted without losing work.

soto does this work. It calls the directory of a branch a workspace.
[Concepts](concepts.md) defines the terms.

## Principles

Every change must keep these principles. The linked records give the reasons.

1. **soto manages worktrees, not the work in them.** `soto exec` runs any other
   command in every worktree of a workspace.
   ([0013](decisions/0013-run-any-command-in-a-workspace-with-soto-exec.md))
2. **No work is lost by surprise.** soto checks before it changes anything, and
   discards work only with an explicit option. The
   [safety rules](commands.md#safety-rules) list the guarantees.
   ([0008](decisions/0008-check-first-and-do-not-undo-a-failed-run.md),
   [0009](decisions/0009-let-remove-decide-about-branches-without-a-question.md))
3. **A person and a coding agent get the same behavior.** soto never asks for
   confirmation, and standard output contains only the result.
   ([0009](decisions/0009-let-remove-decide-about-branches-without-a-question.md))
4. **The directories and Git hold the state.** soto has no database, so its
   view follows every change that the user makes with Git.
   ([0005](decisions/0005-derive-all-state-from-the-layout-and-git.md))
5. **soto never runs code from a repository on its own.** Pulling or cloning
   code cannot change what soto executes.
   ([0010](decisions/0010-run-setup-scripts-only-from-the-config-directory.md))
6. **soto works with a remote, without one, and offline.** When the remote
   cannot be reached, soto uses the state that Git has locally.
   ([0014](decisions/0014-continue-with-the-local-state-when-the-remote-cannot-be-reached.md))

## Out of scope

- **Commit, merge, rebase, or push branches.** This is work inside the
  worktrees (principle 1).
- **Run a setup or teardown script that is stored in a repository**
  (principle 5).
- **Put a group project inside another group project.** Every member of a group
  is a repository project.
  ([0001](decisions/0001-model-repositories-and-groups-as-one-concept-the-project.md))

## Not supported today

No principle excludes these capabilities, but soto does not have them. Each one
needs a decision record before any code:

- Clone repositories
- Print structured output, such as JSON
- Use a bare repository as the source repository of a project
- Run a setup or teardown script for a group project
- Run on Windows

## Does a new capability belong in soto?

It belongs when the answer to every question is yes:

- Is it about creating, preparing, finding, entering, inspecting, or removing
  workspaces?
- Does it do more than `soto exec` or one Git command can do?
- Is its behavior clear for repository projects and for group projects?
- Does it keep every principle?

---
status: accepted
date: 2026-12-31
---

# Undo a setup with a `teardown` script before the worktree is removed

## Context and Problem Statement

The setup script of a repository can leave things outside the worktree, such as
running containers, a server, or a database. `remove` deletes the worktree, but
these things stay. The files that are needed to stop them, such as a compose
file or a file with a process id, are deleted with the worktree. How does soto
let the user undo the setup of a worktree that it removes?

## Decision Drivers

* The user notices when something that the setup started stays behind.
* The user can remove a workspace also when the cleanup does not work.
* A person and a coding agent get the same behavior, without a question.
* soto keeps no record of the scripts that it ran.

## Considered Options

* A `teardown` script that must succeed before the removal
* A `teardown` script that cannot stop the removal
* A hook for each event, such as `pre-remove` and `post-remove`
* A command that the user runs with `soto exec` before `remove`

## Decision Outcome

Chosen option: "A `teardown` script that must succeed before the removal",
because a failed cleanup can be repeated only while the worktree exists.

A repository project can have a `teardown` script next to its `setup` script.
`remove` runs it in each worktree that it is about to delete, after every check
passed. When the script fails, soto keeps that worktree and its branch,
continues with the other repositories, and reports the failure. The option
`--no-teardown` removes the worktree without running the script.

### Consequences

* Good, because a second `remove` runs the script again and completes the
  removal.
* Good, because a workspace with a broken script can be removed with
  `--no-teardown`. The user does not need `--force`, which also discards
  uncommitted changes.
* Good, because `teardown` pairs with `setup`: both names say what the script
  is for.
* Bad, because `remove` takes as long as the script, and a broken script stops
  the removal until the user acts.
* Bad, because soto does not know whether the setup ran. The script must also
  work in a worktree that was never set up, or that is already partly cleaned
  up.
* Bad, because a script that leaves new untracked files in the worktree makes
  Git refuse the removal.
* Bad, because the script does not run when the user deletes the worktree
  without soto.

### Confirmation

Tests will run `remove` against real Git repositories and check that:

* The script runs in the worktree before soto deletes it, and does not run when
  a check fails.
* A failed script keeps the worktree and the branch, and the other members of
  the workspace are removed.
* A second `remove` completes the removal.
* `--no-teardown` skips the script, and `--force` does not.

## Pros and Cons of the Options

### A `teardown` script that must succeed before the removal

* Good, because the worktree still has the files that the cleanup needs.
* Bad, because it needs an option to skip a broken script.

### A `teardown` script that cannot stop the removal

* Good, because a broken script never blocks `remove`, so no option is needed.
* Bad, because after a failure the worktree is gone, and the user must clean up
  by hand without its files.

### A hook for each event, such as `pre-remove` and `post-remove`

* Good, because it covers other moments, such as a notification after the
  removal.
* Bad, because each hook needs its own rules for when it runs and what a
  failure means, and only the cleanup before the removal has a known need.
* Bad, because `setup` is named for its purpose, so names for events would add
  a second way to name scripts.

### A command that the user runs with `soto exec` before `remove`

* Good, because soto needs no new feature.
* Bad, because the user or the agent must remember it for every workspace, and
  nothing reports that it was forgotten.
* Bad, because it runs before the checks of `remove`. When a check fails, the
  workspace stays but its services are already stopped.

## More Information

* [Check first, and do not undo a failed run](0008-check-first-and-do-not-undo-a-failed-run.md)
  gives the reason why a second run completes a failed one.
* [Run setup scripts only from the config directory](0010-run-setup-scripts-only-from-the-config-directory.md)
  gives the reason why the `teardown` script can come only from there.
* [Derive all state from the layout and Git](0005-derive-all-state-from-the-layout-and-git.md)
  gives the reason why soto does not record whether the setup ran.

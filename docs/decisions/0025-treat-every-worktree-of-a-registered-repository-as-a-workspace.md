---
status: accepted
date: 2027-01-02
---

# Treat every worktree of a registered repository as a workspace

## Context and Problem Statement

soto creates workspaces under the workspace root, and finds them only there. A
person, a coding agent, or another tool can also add a worktree to the same
repository with Git, in any directory. soto does not show such a worktree and
cannot enter or remove it, although Git lists it together with the others.

This also affects a person who starts to use soto in a repository that already
has worktrees: soto shows none of their current work. Which worktrees of a
registered repository does soto manage?

## Decision Drivers

* A person who already has worktrees can start to use soto without moving or
  creating them again.
* A person finds every branch that is checked out, and can remove the worktrees
  that nobody needs, whichever tool created them.
* A command does the same for every workspace that soto shows.
* Any person or tool can compute where `create` puts a workspace.
* No work is lost by surprise.

## Considered Options

* Every worktree on a branch is a workspace
* Only worktrees under the workspace root are workspaces
* Show the other worktrees, but do not remove them

## Decision Outcome

Chosen option: "Every worktree on a branch is a workspace", because it is the
only option that makes soto useful for existing worktrees and gives every
command one behavior.

The workspace root and the names of the directories are rules of `create`. They
say where soto puts a new workspace. They do not say what a workspace is.

These rules apply:

* **Repository project:** every linked worktree that Git lists for the
  repository and that is on a branch is a workspace, in any directory and with
  any directory name.
* **Group project:** a workspace is still the directory in which `create` puts
  one worktree for each member. Those worktrees belong to the workspace of the
  group, and are not also workspaces of the member.
* **Same behavior:** `list`, `switch`, `exec`, and `remove` do not distinguish
  who created a workspace. `remove` runs the same checks and the same teardown
  script, and follows the same branch rules.
* **`create` for a branch that has a workspace:** soto uses that workspace where
  it is, and does not move it.
* **Source repository:** the main worktree of a repository is never a
  workspace, so soto never removes it.
* **Detached HEAD:** a worktree that is not on a branch is not a workspace,
  because a workspace is one branch of one project.
* **Locked worktree:** `remove` refuses a worktree that is locked in Git, also
  with `--force`. A lock is how Git records that a worktree must stay. The user
  can unlock it with Git.

### Consequences

* Good, because soto is useful for the existing worktrees of a repository as soon
  as the repository is registered.
* Good, because one list shows the work on every branch of a repository, and one
  command removes what is finished.
* Good, because a workspace stays visible after the user moves its worktree to
  another directory or to another branch with Git.
* Good, because a setup script can prepare a worktree that another tool created,
  with `create --setup`.
* Bad, because the path of an existing workspace can no longer always be
  computed from the project id and the branch name. A tool has to ask soto or
  Git for it.
* Bad, because soto does not know whether another tool still uses a worktree that
  the user removes, unless the worktree is locked.
* Bad, because the list also contains the temporary worktrees of other tools.
* Bad, because a worktree of a member outside the directory of a group is a
  workspace of the member only. `create` for the group still fails when that
  worktree has the branch checked out.

### Confirmation

Tests will add worktrees with Git, outside the workspace root, to real
repositories and check that:

* `list`, `switch`, `exec`, and `remove` handle them like a workspace that
  `create` made, including the checks, the teardown script, and the branch
  rules.
* `create` for their branch adds no worktree and returns their path.
* `list` does not show the source repository, a worktree with a detached HEAD, or
  a member worktree of a group as a workspace of a repository project.
* `remove` keeps a locked worktree, also with `--force`.
* A workspace stays in the list after `git switch` and after
  `git worktree move`.

## Pros and Cons of the Options

### Every worktree on a branch is a workspace

* Good, because Git already lists every worktree, so soto needs no record of its
  own.
* Bad, because soto can remove directories that it did not create.

### Only worktrees under the workspace root are workspaces

* Good, because soto never touches a directory of another tool.
* Good, because the project id and the branch name always give the path.
* Bad, because the user must handle all other worktrees with Git, or first move
  each one to the path that soto expects. A person with many worktrees has to do
  this work before soto is useful to them.

### Show the other worktrees, but do not remove them

* Good, because the user can find and enter every worktree, and soto deletes only
  what it created.
* Bad, because `remove` refuses a workspace that `list` shows, so the user has to
  know who created it.

## More Information

* [Place all workspaces under one root](0004-place-all-workspaces-under-one-root.md)
  and
  [Name the workspace directory after the project and the branch](0020-name-the-workspace-directory-after-the-project-and-the-branch.md)
  still decide where `create` puts a workspace. For repository projects, what
  they say about how the other commands find a workspace no longer applies.
* [Derive all state from the layout and Git](0005-derive-all-state-from-the-layout-and-git.md)
  gives the reason why soto asks Git and keeps no record of the worktrees.
* [Undo a setup with a `teardown` script before the worktree is removed](0016-undo-a-setup-with-a-teardown-script-before-the-worktree-is-removed.md)
  explains why a teardown script must also work in a worktree that was never set
  up.
* [`git worktree`](https://git-scm.com/docs/git-worktree) describes linked
  worktrees and locks.

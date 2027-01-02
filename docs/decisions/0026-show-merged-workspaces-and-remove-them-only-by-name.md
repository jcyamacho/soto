---
status: accepted
date: 2027-01-02
---

# Show merged workspaces, and remove them only by name

## Context and Problem Statement

A workspace stays on disk after its branch is merged. A user with many
workspaces needs to know which ones are finished, and wants to delete them
without losing anything that is still needed.

soto can tell from Git whether the work of a workspace is merged. It cannot tell
whether a person, an agent, or another tool still uses the directory, or whether
the files that Git ignores still matter. Every worktree of a registered
repository is a workspace, also when another tool created it. How does soto help
the user find and remove finished workspaces?

## Decision Drivers

* soto deletes nothing that the user did not expect.
* A person sees at a glance which workspaces are finished.
* A command does the same for every workspace, whichever tool created it.
* A workspace that was just created does not look finished.
* A branch counts as merged also after a squash or a rebase.
* soto works with any Git host and offline, and keeps no record of its own about
  workspaces.

## Considered Options

* Show merged workspaces, and remove them only by name
* Remove all merged workspaces with one option
* Remove with one option only the merged workspaces under the workspace root

## Decision Outcome

Chosen option: "Show merged workspaces, and remove them only by name", because it
is the only option in which the user chooses every workspace that soto deletes
and every workspace follows the same rules.

`soto remove` takes the names of one or more branches, and has no option that
selects workspaces. soto shows `merged` as the state of a finished workspace.

soto decides this state from Git. It compares each branch with the base branch:

* **No commits of its own:** the base branch itself once pointed to the tip of
  the branch. Git answers this with the chain of first parents of the base
  branch.
* **Merged:** the base branch contains the tip in another way, or merging the
  branch into the base branch would change nothing.
* **Unmerged:** any other case, and when the base branch is unknown.

A workspace is merged when it has no uncommitted changes, at least one of its
branches is merged, and every other branch is merged or has no commits of its
own. The last part covers a group workspace in which the change did not need
every repository.

Neither showing the state nor removing a workspace contacts the remote.

### Consequences

* Good, because a wrong `merged` state deletes nothing by itself.
* Good, because one command can still remove several finished workspaces.
* Good, because a workspace that fails a check stops only a removal that names
  it.
* Bad, because the user or the agent must copy the names from the list into
  another command.
* Bad, because soto sees a merge on the remote only after the next fetch. Until
  then, the workspace does not look finished, and `remove` can keep its local
  branch.
* Bad, because existing scripts that use `remove --merged` fail.
* Bad, because soto does not recognize a branch that was merged by fast-forward.
  Git has the same history for it as for a new branch.
* Bad, because soto does not recognize a squashed branch when the base branch
  later changed the same lines.
* Bad, because a new workspace looks merged when it starts from a branch that a
  merge commit already added to the base branch.
* Bad, because soto must compare every branch with its base branch to show the
  state, which takes time.

### Confirmation

Tests will run the commands against real Git repositories and check that:

* A branch that was merged by a merge commit, a squash, or a rebase is merged.
* A new branch is not merged, also after the base branch received more commits.
* A branch with new commits after its merge is not merged.
* A group workspace with one unmerged branch is not merged.
* A workspace with uncommitted changes is not merged.
* `remove` fails without a branch name and removes nothing.

## Pros and Cons of the Options

### Show merged workspaces, and remove them only by name

* Good, because the user reads the name of each workspace before soto deletes it.
* Bad, because it takes two steps.

### Remove all merged workspaces with one option

* Good, because one command removes all finished workspaces of a project.
* Bad, because it can delete a merged worktree that another tool still uses.
* Bad, because it deletes ignored files, such as a local database, in several
  workspaces at once.
* Bad, because it must fetch first to find recent merges, so it can remove more
  workspaces than the list showed as merged.
* Bad, because one workspace that fails a check, such as a locked worktree, stops
  the removal of all of them.

### Remove with one option only the merged workspaces under the workspace root

* Good, because one command never deletes a worktree that another tool created
  elsewhere.
* Bad, because the same command treats two workspaces differently only because of
  their directories.
* Bad, because it still deletes ignored files in several workspaces at once.

## More Information

* This record replaces
  [Find merged workspaces from Git and remove them together](0019-find-merged-workspaces-from-git-and-remove-them-together.md).
  The rules that decide whether a workspace is merged are the same. That record
  also compares them with a minimum age and with a request to the Git host.
* [Treat every worktree of a registered repository as a workspace](0025-treat-every-worktree-of-a-registered-repository-as-a-workspace.md)
  explains why `remove` also deletes worktrees that another tool created.
* [Derive all state from the layout and Git](0005-derive-all-state-from-the-layout-and-git.md)
  gives the reason why soto keeps no record of finished workspaces.
* [Let `remove` decide about branches without a question](0009-let-remove-decide-about-branches-without-a-question.md)
  gives the reason why soto does not ask for confirmation instead.

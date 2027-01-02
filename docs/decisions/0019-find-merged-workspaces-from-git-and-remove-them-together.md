---
status: superseded by ADR-0026
date: 2027-01-02
---

# Find merged workspaces from Git and remove them together

## Context and Problem Statement

A workspace stays on disk after its branch is merged. `list` shows a merged
workspace and an unfinished one in the same way when neither has uncommitted
changes, and `remove` needs the name of each branch. A user with many
workspaces must therefore find out for each one, and for each repository of a
group workspace, whether the work is merged. How does soto find the workspaces
whose work is finished, and let the user remove them together?

## Decision Drivers

* A workspace that was just created is not removed as finished.
* A branch counts as merged also after a squash or a rebase.
* A group workspace gets one answer for all its repositories.
* soto works with any Git host, and offline.
* soto keeps no record of its own about workspaces.

## Considered Options

* Decide from Git, and leave out branches without their own commits
* Decide from Git, and leave out workspaces below a minimum age
* Ask the Git host whether the pull request is merged
* Show merged workspaces, and remove them only by name

## Decision Outcome

Chosen option: "Decide from Git, and leave out branches without their own
commits", because it recognizes a new workspace by its content, works with
every host, and needs no record.

soto compares each branch with the base branch:

* **No commits of its own:** the base branch itself once pointed to the tip of
  the branch.
* **Merged:** the base branch contains the tip in another way, or merging the
  branch into the base branch would change nothing.
* **Unmerged:** any other case, and when the base branch is unknown.

Git answers the first condition with the chain of first parents of the base
branch.

A workspace is merged when it has no uncommitted changes, at least one of its
branches is merged, and every other branch is merged or has no commits of its
own. The last part covers a group workspace in which the change did not need
every repository.

`list` shows `merged` as the state of such a workspace. `remove --merged`
removes all merged workspaces of one project, with the same checks, scripts,
and branch rules as a removal by name. It takes no branch names and cannot be
combined with `--force`.

`remove --merged` first fetches the base branch of each repository. When the
remote cannot be reached, it prints a warning and uses the local state. `list`
does not contact the remote.

### Consequences

* Good, because one command removes the finished workspaces of a project, and
  unfinished and new ones stay.
* Good, because a group workspace is removed only when the work in all its
  repositories is merged.
* Good, because a wrong answer in most cases keeps a workspace, and the user
  can still remove it by name.
* Bad, because soto does not recognize a branch that was merged by
  fast-forward. Git has the same history for it as for a new branch.
* Bad, because soto does not recognize a squashed branch when the base branch
  later changed the same lines.
* Bad, because a new workspace counts as merged when it starts from a branch
  that a merge commit already added to the base branch. Its removal loses no
  commit, but a person or an agent could be about to use it.
* Bad, because `list` can show a merged workspace as unfinished until the next
  fetch, so `remove --merged` can remove more workspaces than `list` showed as
  merged.
* Bad, because Git does not report ignored files as changes. `remove --merged`
  deletes them, such as a local database, in several workspaces at once.
* Bad, because one workspace that fails a check stops the removal of all of
  them until the user handles it.
* Bad, because `list` must compare every branch with its base branch, which
  takes more time.

### Confirmation

Tests will run `list` and `remove --merged` against real Git repositories and
check that:

* A branch that was merged by a merge commit, a squash, or a rebase is merged.
* A new branch is not merged, also after the base branch received more commits.
* A branch with new commits after its merge is not merged.
* A group workspace with one unmerged branch stays, and one with merged
  branches and branches without their own commits is removed.
* A workspace with uncommitted changes stays.
* `remove --merged` sees a merge that happened on the remote after the last
  fetch, and works without a connection.

## Pros and Cons of the Options

### Decide from Git, and leave out branches without their own commits

* Good, because the answer depends only on the commits, so it is the same at
  any time and on any computer with the same commits.
* Bad, because it cannot tell a new branch from one that was merged by
  fast-forward.

### Decide from Git, and leave out workspaces below a minimum age

* Good, because it also finds branches that were merged by fast-forward.
* Bad, because a workspace that was created early and not used yet is removed
  when it reaches the age.
* Bad, because a workspace that was finished quickly stays until it reaches the
  age.
* Neutral, because Worktrunk, another worktree manager, uses this rule with a
  default of one day.

### Ask the Git host whether the pull request is merged

* Good, because the answer is correct for every way to merge, also when the
  base branch changed later.
* Bad, because soto would need a client and a login for each host.
* Bad, because it gives no answer offline, or for a branch without a pull
  request.

### Show merged workspaces, and remove them only by name

* Good, because the user sees and chooses each workspace that is removed.
* Bad, because the user or the agent must copy the names from the list into
  another command.

## More Information

* [Show merged workspaces, and remove them only by name](0026-show-merged-workspaces-and-remove-them-only-by-name.md)
  replaces this record. It keeps the rules that decide whether a workspace is
  merged, and removes `remove --merged`.
* [Derive all state from the layout and Git](0005-derive-all-state-from-the-layout-and-git.md)
  gives the reason why soto keeps no record of finished workspaces.
* [Check first, and do not undo a failed run](0008-check-first-and-do-not-undo-a-failed-run.md)
  gives the reason why a failed check stops the whole removal.
* [Let `remove` decide about branches without a question](0009-let-remove-decide-about-branches-without-a-question.md)
  gives the reason why `remove --merged` does not ask for confirmation.
* [Continue with the local state when the remote cannot be reached](0014-continue-with-the-local-state-when-the-remote-cannot-be-reached.md)
  gives the reason why a failed contact is a warning.
* Worktrunk documents its minimum age under
  [`wt step prune`](https://worktrunk.dev/step/).

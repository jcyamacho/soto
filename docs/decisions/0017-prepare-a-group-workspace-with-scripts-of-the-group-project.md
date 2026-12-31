---
status: accepted
date: 2026-12-31
---

# Prepare a group workspace with scripts of the group project

## Context and Problem Statement

The `setup` and `teardown` scripts of a repository prepare and clean up one
worktree. A workspace of a group project can also need steps that belong to no
single member, for example to start one set of containers that every member
uses, or to link a package of one member into another. How does the user prepare
and clean up what the members of a group workspace share?

## Decision Drivers

* The steps of a group run only in the workspaces of that group.
* The steps run when the worktrees of all members exist and are ready.
* The setup of a repository is defined once, also when several groups use it.
* `remove` never deletes a file that can be the work of the user, unless the
  user asks for it.

## Considered Options

* `setup` and `teardown` scripts of the group project, in addition to those of
  the members
* `setup` and `teardown` scripts of the group project, in place of those of the
  members
* The scripts of one member
* Commands that the user runs after `create` and before `remove`

## Decision Outcome

Chosen option: "`setup` and `teardown` scripts of the group project, in addition
to those of the members", because only the group project knows which
repositories work together, and each repository keeps its own setup.

A group project can have a `setup` and a `teardown` script in its project
directory. Each one runs in the workspace directory, once for the whole
workspace and not once for each member. The scripts get the id of the group
project, the branch, and the path of the workspace. They get no source
repository and no worktree, because a group has several.

* **Setup:** `create` runs it after the setup scripts of the members, when it
  added a worktree or the user asked to run the setup again. It does not run
  when a member has no worktree, when the setup of a member failed in the same
  run, or when the user asked to skip the setup.
* **Teardown:** `remove` runs it after every check passed and before the
  teardown scripts of the members. When it fails, soto removes nothing from that
  workspace. `--no-teardown` skips it together with the scripts of the members.

`remove` still refuses to delete files in the workspace directory that soto did
not create. The scripts are no exception, because soto keeps no record of what a
script wrote and cannot tell a generated file from the work of the user.

### Consequences

* Good, because the shared steps are in one place and do not run when a member
  is used alone or in another group.
* Good, because the names and the rules for a failure are the same as for a
  repository, so the user learns them once.
* Good, because the shared services stop before soto cleans up the members that
  use them.
* Bad, because a setup script that writes a file directly in the workspace
  directory makes every `remove` fail until the user deletes the file or passes
  `--force`, which also discards uncommitted changes. A fixed file belongs in
  the shared files of the group, which soto links. A generated file belongs in a
  member worktree, at a path that Git ignores.
* Bad, because a tool that must write in the directory above the members, such
  as a package manager that installs one set of dependencies for all of them,
  does not fit this rule.
* Bad, because the setup script runs again when `create` adds a member to an
  existing workspace. It must work in a workspace that is already set up.
* Bad, because soto does not know whether the setup of a member failed in an
  earlier run. A later `create` that adds another member then runs the script of
  the group although that member is not ready.
* Bad, because the teardown script runs again when an earlier `remove` stopped
  before the end. It must work when some member worktrees are already gone.

### Confirmation

Tests will run `create` and `remove` against real Git repositories and check
that:

* The setup script runs once, in the workspace directory, after the setup
  scripts of all members.
* The setup script does not run when a member has no worktree or its setup
  failed, and a later `create` that asks for the setup runs it.
* The teardown script runs before the teardown scripts of the members, and does
  not run when a check fails.
* A failed teardown script keeps every worktree and branch of the workspace, and
  `--no-teardown` skips it.
* A file that the setup script writes in the workspace directory makes `remove`
  fail without `--force`.

## Pros and Cons of the Options

### `setup` and `teardown` scripts of the group project, in addition to those of the members

* Good, because a change to the setup of a repository reaches every group that
  uses it.
* Bad, because one `create` can run scripts from several projects, so the user
  has to know the order.

### `setup` and `teardown` scripts of the group project, in place of those of the members

* Good, because one script shows everything that happens in the workspace.
* Bad, because each group has to repeat the setup of its members, and the copies
  become different over time.

### The scripts of one member

* Good, because soto needs no new feature. The script of the last member already
  runs when all worktrees exist.
* Bad, because the script also runs when the repository is used alone or in
  another group, and it gets the id of the repository and not that of the group.
* Bad, because the script runs also when the setup of an earlier member failed.
* Bad, because the shared steps depend on the order of the members.

### Commands that the user runs after `create` and before `remove`

* Good, because soto needs no new feature.
* Bad, because the user or the agent must remember them for every workspace, and
  nothing reports that they were forgotten.

## More Information

* [Model repositories and groups as one concept, the project](0001-model-repositories-and-groups-as-one-concept-the-project.md)
  gives the reason why the setup of a repository is defined once.
* [Derive all state from the layout and Git](0005-derive-all-state-from-the-layout-and-git.md)
  gives the reason why soto does not record what a script wrote.
* [Link the shared files of a group project into its workspaces](0006-link-the-shared-files-of-a-group-project-into-its-workspaces.md)
  describes the place for fixed files that belong to no member.
* [Run setup scripts only from the config directory](0010-run-setup-scripts-only-from-the-config-directory.md)
  gives the reason why the scripts of a group can come only from there.
* [Run a setup script again only on request](0015-run-a-setup-script-again-only-on-request.md)
  describes how the user repeats a setup.
* [Undo a setup with a `teardown` script before the worktree is removed](0016-undo-a-setup-with-a-teardown-script-before-the-worktree-is-removed.md)
  gives the reason why a failed teardown stops the removal.

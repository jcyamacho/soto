# Concepts

soto manages Git worktrees as workspaces. This document defines the terms that
the commands and the other documents use.

## Project

A project is the only kind of thing that a user registers. A project has an id
and one of two forms:

- A **repository project** has a `path` to a Git repository on disk. That
  repository is the **source repository** of the project.
- A **group project** has `members`. Each member is the id of a repository
  project.

A group cannot contain another group, because every member must be a
repository project.

Two group projects can list the same member. For example, `checkout` can
contain `api` and `web`, and `billing` can contain `api` and `ledger`. The
setup of `api` is defined once, in the project `api`.

An id can contain letters, digits, `.`, `_`, and `-`. An id must start with a
letter or a digit.

## Workspace

A workspace is one branch of one project. The pair of project id and branch
name identifies a workspace. The directory of a workspace is its **workspace
directory**.

- A workspace of a repository project is one worktree. The workspace directory
  is that worktree.
- A workspace of a group project is a directory that contains one worktree for
  each member. Every member worktree is on the branch of the workspace.

Git allows a branch to be checked out in only one worktree. Therefore one
branch of a repository belongs to at most one workspace at a time.

## Which worktrees are workspaces

soto keeps no database. It asks Git which worktrees each repository has and which
branch each one is on.

**Repository project.** Every linked worktree of the repository that is on a
branch is a workspace. It can be in any directory and have any directory name, and
it does not matter whether soto, the user, or another tool created it. `list`,
`switch`, `exec`, and `remove` treat all of them in the same way. To use soto for
worktrees that already exist, register their repository with
[`soto project add`](commands.md#soto-project-add).

These worktrees are not workspaces of a repository project:

- The source repository itself, which is the main worktree
- A worktree with a detached HEAD, because a workspace is one branch. During a
  rebase, a worktree has a detached HEAD too.
- A member worktree in the workspace of a group project, which belongs to that
  workspace

**Group project.** A workspace is a directory at the place that the
[layout](#workspace-layout) gives it, in which at least one member worktree is on
the branch of that directory. soto does not combine worktrees from other
directories into a group workspace.

([0025](decisions/0025-treat-every-worktree-of-a-registered-repository-as-a-workspace.md))

## Workspace layout

The layout says where `soto create` puts a new workspace. The **workspace root**
is the directory for the new workspaces of all projects. The default is `~/soto`.
A project can set its own root.

```text
<workspace-root>/<project>/<project>-<branch>             repository project
<workspace-root>/<project>/<project>-<branch>/<member>    group project
```

`<member>` is the project id of the member.

In the directory name, soto replaces each `/` of the branch name with `-`. For
example, soto creates the branch `feature/login` of project `api` at
`~/soto/api/api-feature-login`. A workspace that the user moved, or that another
tool created, has another path. `soto switch <branch>` prints the path of any
workspace.

The name contains the project id because many tools, such as Docker Compose,
identify a project only by the name of its directory.
([0020](decisions/0020-name-the-workspace-directory-after-the-project-and-the-branch.md))

### Two branches with the same directory name

Two branches of one project can map to the same directory name, for example
`feature/x` and `feature-x`. soto can create a workspace for only one of them.
`soto create` fails in its check step for the second branch, and names the branch
that uses the directory.

In a group project, `soto switch`, `soto exec`, and `soto remove` compute the
directory from the branch name, and then read the branches of its worktrees from
Git. When none of them is on that branch, the command treats the workspace as not
found.

## How soto selects the project

Every command that acts on one project uses the first rule that matches:

1. The option `-p <id>` or `--project <id>` is present. soto uses that
   project.
2. The current directory is inside the workspaces of a registered project,
   at `<workspace-root>/<project>/` or below. soto uses that project. This
   rule also applies when the current directory is inside a member worktree
   of a group workspace.
3. The current directory is inside the source repository of a repository
   project, or inside any worktree of that repository. soto uses that project.
4. The command is `create`, and the current directory is inside a Git
   repository that is not registered. soto registers the repository, then uses
   the new project.
5. Otherwise the command fails and tells the user to pass `-p`.

Details:

- Rule 2 uses the workspace root of each project, which is the root of the
  project or the global root. If workspace roots are nested, the deepest
  matching directory wins.
- Rule 3 compares the Git common directory of the current directory with the
  Git common directory of each source repository. All worktrees of one
  repository share one common directory.
- To act on one member repository when the current directory is inside a group
  workspace, pass `-p <member-id>`.
- `soto list` and the picker of `soto switch` do not use these rules. Without
  `-p`, they cover all projects.

## Registration

Registration creates the directory `projects/<id>` in the config directory,
with a `project.toml` file. A group project also gets an empty directory `files`
for its [linked files](configuration.md#linked-files-of-a-group-project). soto
never registers a project twice: registration fails when the id exists.

### Automatic registration

`soto create` registers the repository of the current directory when no
project has it as `path`, and prints one line that says so.

- The path is the main worktree of the repository, also when the current
  directory is in a linked worktree.
- soto writes the path with `~` when the repository is inside the home
  directory, so that the file works on another computer with the same layout.
- The id is the directory name of the main worktree.
- If a project with that id exists, or the directory name is not a valid id,
  `create` fails and prints the `soto project add` command that registers the
  repository under another id.

Registration happens before the check step of `create`. The project stays
registered when a check fails afterwards.

Only `create` registers a project automatically. Commands that only read never
register anything.

### Explicit registration

`soto project add` registers a repository project under a chosen id, or a
group project. See [Commands](commands.md#soto-project-add).

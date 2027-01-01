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

## Workspace layout

The **workspace root** is the directory that contains all workspace
directories. The default is `~/soto`. A project can set its own root.

```text
<workspace-root>/<project>/<project>-<branch>             repository project
<workspace-root>/<project>/<project>-<branch>/<member>    group project
```

`<member>` is the project id of the member.

In the directory name, soto replaces each `/` of the branch name with `-`. For
example, the branch `feature/login` of project `api` is at
`~/soto/api/api-feature-login`. Any person or tool can compute the path of a
workspace from the project id and the branch name.

The name contains the project id because many tools, such as Docker Compose,
identify a project only by the name of its directory.
([0020](decisions/0020-name-the-workspace-directory-after-the-project-and-the-branch.md))

soto keeps no database. It finds workspaces by reading these directories and
by asking Git which branch each worktree is on.

### Two branches with the same directory name

Two branches of one project can map to the same directory name, for example
`feature/x` and `feature-x`. Only one of them can have a workspace:

- `soto create` fails in its check step for the second branch, and names the
  branch that uses the directory.
- `soto switch` and `soto remove` compute the directory from the branch name,
  then read the branch of the worktree from Git. If Git reports another
  branch, the command treats the workspace as not found.
- `soto list` shows a workspace only when the name of its directory matches the
  project and the branch that Git reports for at least one of its worktrees. The
  workspace of a repository project is therefore absent from the list after the
  user moves its worktree to another branch with `git switch`.

### Worktrees created by other tools

soto recognizes a worktree that another tool created when it selects the project
from the current directory. `list`, `switch`, and `remove` see only the
workspace root. To bring the branch into soto, remove the worktree with
`git worktree remove`, then run `soto create` with the same branch. soto reuses
the local branch, so no commit is lost.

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

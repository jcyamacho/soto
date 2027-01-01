---
status: accepted
date: 2027-01-01
---

# Name the workspace directory after the project and the branch

## Context and Problem Statement

All workspaces of a project are in one directory, which has the project id as
its name. The name of each workspace directory comes only from the branch, for
example `~/soto/memo/login`.

Many tools identify a project by the name of its directory and ignore the rest
of the path. Docker Compose uses it as the default project name, which separates
the containers of one project from those of another. Editors, terminals, and
shell prompts show it to tell the user where they are.

For these tools, the workspaces of two projects on the branch `login` have the
same name, and nothing shows which project each one belongs to. Which name does
a workspace directory get, so that it identifies the workspace?

## Decision Drivers

* The name of the directory alone identifies the project and the branch.
* Any person or tool can compute the path from the project id and the branch
  name.
* A tool that identifies a project by its directory name does not confuse a
  workspace with another workspace or with the source repository.
* The rule is the same for repository projects and group projects.

## Considered Options

* The project id and the branch in the directory name
* Only the branch in the directory name
* A directory with the project id inside the directory of the branch
* The project id and the branch in the directory name, without a directory for
  the project
* A name pattern that the user configures

## Decision Outcome

Chosen option: "The project id and the branch in the directory name", because
it is the only option with a fixed rule that shows both parts in the last
element of the path and still keeps the workspaces of each project together.

The name is the project id, a `-`, and the branch name with each `/` replaced by
`-`:

| Project              | Branch          | Path below the workspace root |
| -------------------- | --------------- | ----------------------------- |
| `memo`, a repository | `feature/login` | `memo/memo-feature-login`     |
| `checkout`, a group  | `promo`         | `checkout/checkout-promo`     |

The worktrees of a group workspace keep the id of the member as their name, for
example `checkout/checkout-promo/api`.

### Consequences

* Good, because Docker Compose keeps the containers of each workspace of a
  repository project separate without any configuration.
* Good, because a tool that shows only the directory name shows the project and
  the branch.
* Bad, because the path contains the project id twice, and a tool that also
  shows the branch shows it twice.
* Bad, because soto does not find workspaces that have the earlier name. The
  user has to remove them before the update, or move their worktrees with Git.
* Bad, because the member worktrees have the same name in every workspace of a
  group. Inside a member, these tools still need a name from the user.

### Confirmation

Tests will run the commands against real Git repositories and check that:

* `create` uses the new name for a repository project and for a group project,
  also when the branch name contains `/`.
* `list`, `switch`, `exec`, and `remove` find a workspace with the new name.
* `list` does not show a directory whose name does not match the project and the
  branch.

## Pros and Cons of the Options

### The project id and the branch in the directory name

* Good, because the path still identifies the project by its parent directory.
* Bad, because the name is longer.

### Only the branch in the directory name

* Good, because the path is short and repeats nothing.
* Good, because existing workspaces stay valid.
* Bad, because workspaces of different projects on branches with the same name
  have the same directory name, so Docker Compose mixes their containers.
* Bad, because the user has to configure each tool to see the project.

### A directory with the project id inside the directory of the branch

* Good, because a tool that shows the directory and the branch repeats nothing.
* Good, because a repository project gets the same structure as a group project.
* Bad, because all workspaces of a project have the same directory name, and the
  source repository usually has it too. A Docker Compose command in one of them
  can then stop the containers of another.
* Bad, because a tool that shows only the directory name does not tell these
  workspaces apart.

### The project id and the branch in the directory name, without a directory for the project

* Good, because the path contains the project id only once.
* Bad, because the path does not always identify the project. The directory
  `api-web-login` can belong to the project `api` or to the project `api-web`.

### A name pattern that the user configures

* Good, because each user chooses what their tools show.
* Bad, because a person or a tool has to read the configuration of the user to
  compute a path.
* Bad, because a change of the pattern hides all existing workspaces from soto.

## More Information

* [Place all workspaces under one root](0004-place-all-workspaces-under-one-root.md)
  gives the reason why a path can be computed from the project id and the branch
  name.
* [Derive all state from the layout and Git](0005-derive-all-state-from-the-layout-and-git.md)
  gives the reason why soto finds a workspace only by the name of its directory.
* [Docker Compose: Specify a project name](https://docs.docker.com/compose/how-tos/project-name/)
  describes the default project name.

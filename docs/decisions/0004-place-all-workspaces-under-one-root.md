---
status: accepted
date: 2026-12-18
---

# Place all workspaces under one root

## Context and Problem Statement

Every workspace needs a directory. The workspace of a group project contains
the worktrees of repositories that live in different places. Where does soto
create workspaces?

## Considered Options

* Workspaces under one root
* Workspaces next to the repository

## Decision Outcome

Chosen option: "Workspaces under one root", because a group project has
members in different places, so it has no natural location next to a
repository.

### Consequences

* Good, because one root gives a path that any person or tool can compute
  from the project id and the branch name.
* Neutral, because a project can set its own root with `workspace_root`.
* Bad, because `list`, `switch`, and `remove` see only the workspace root, so
  they do not see a worktree that another tool created elsewhere.

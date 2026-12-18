---
status: accepted
date: 2026-12-18
---

# Link the shared files of a group project into its workspaces

## Context and Problem Statement

A workspace of a group project often needs files that belong to no member, for
example an `AGENTS.md` that explains how the member repositories relate. Edits
to these files must survive the removal of a workspace. How does soto place
such files in every workspace of the group?

## Considered Options

* Symbolic links to the `files` directory of the project
* Copies of the files
* The workspace directory as a Git repository of its own

## Decision Outcome

Chosen option: "Symbolic links to the `files` directory of the project",
because a copy loses the edits when the workspace is removed, and an outer
repository makes search tools skip the member directories when it ignores
them, and removing the outer worktree can delete a member worktree.

### Consequences

* Good, because an edit made in any workspace changes the one file in the
  `files` directory.
* Neutral, because soto never replaces an existing file with a link; it warns
  and leaves the file unchanged.
* Bad, because some search tools do not follow symbolic links. For example,
  ripgrep skips them by default, so a linked `AGENTS.md` is readable by its
  path but can be absent from search results.

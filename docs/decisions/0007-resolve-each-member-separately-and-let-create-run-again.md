---
status: accepted
date: 2026-12-18
---

# Resolve each member separately and let `create` run again

## Context and Problem Statement

When soto creates a workspace of a group project, each member repository can
be in a different state: the branch can exist locally, only on the remote, or
nowhere, and a member worktree can already exist. How does `create` handle
members in different states?

## Considered Options

* Resolve each member separately, and let `create` run again
* Require the same state in every member

## Decision Outcome

Chosen option: "Resolve each member separately, and let `create` run again",
because real work starts in one repository and grows, so requiring the same
state in every member fails often.

### Consequences

* Good, because one workspace can mix members that soto created, reused, and
  tracked.
* Good, because running `create` again completes a workspace and reports the
  existing worktrees as `exists`.

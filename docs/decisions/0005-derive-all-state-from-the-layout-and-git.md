---
status: accepted
date: 2026-12-18
---

# Derive all state from the layout and Git

## Context and Problem Statement

soto lists, finds, and removes workspaces, so it must know which workspaces
exist and which branch each one holds. The user can also run git commands in
any worktree directly. Where does soto keep this state?

## Considered Options

* No database: the layout and Git hold the state
* A database

## Decision Outcome

Chosen option: "No database: the layout and Git hold the state", because the
layout and Git already hold the state, and a database could disagree with them
after the user runs a git command directly.

### Consequences

* Good, because the only inputs of soto are the config directory, the
  workspace root on disk, and what Git reports.
* Good, because soto finds workspaces by reading the directories of the
  layout and asking Git which branch each worktree is on, so its view follows
  every change that the user makes with Git.

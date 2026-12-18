---
status: accepted
date: 2026-12-18
---

# Run setup scripts only from the config directory

## Context and Problem Statement

A new worktree often needs preparation, such as installing dependencies or
linking an `.env` file. soto runs a setup script for that. Where can the setup
script of a project come from?

## Considered Options

* Setup scripts only from the config directory
* Setup scripts stored in the repository

## Decision Outcome

Chosen option: "Setup scripts only from the config directory", because a
script in the repository would run code that arrived with a pull.

### Consequences

* Good, because pulling or cloning code cannot change what soto executes.
* Bad, because soto never runs a setup script stored in a repository, so
  every user keeps the script in their own config directory.

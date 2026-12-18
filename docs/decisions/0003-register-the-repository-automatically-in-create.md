---
status: accepted
date: 2026-12-18
---

# Register the repository automatically in `create`

## Context and Problem Statement

soto acts only on registered projects. `soto create` is the first command that
a user runs in a repository. Does the user have to register the repository
before the first `create`?

## Considered Options

* Automatic registration in `create`
* A required registration command

## Decision Outcome

Chosen option: "Automatic registration in `create`", because with a required
registration command the most basic command would fail the first time in
every repository.

### Consequences

* Good, because the registered data is the id and the path, so the user
  decides nothing.
* Bad, because automatic registration can leave a project whose repository
  was later deleted. `soto project list` marks it as `missing`, and soto does
  not delete it, because its directory can contain a setup script.

## More Information

`soto project add` registers a project explicitly, and is the only way to
register a group project.

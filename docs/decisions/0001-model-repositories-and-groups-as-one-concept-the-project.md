---
status: accepted
date: 2026-12-18
---

# Model repositories and groups as one concept, the project

## Context and Problem Statement

soto works with single repositories and with sets of repositories that share a
branch. The user registers what soto works with, and every command acts on
something registered. How does soto model what a user registers?

## Considered Options

* One concept, the project, with two forms
* Two concepts, repositories and projects

## Decision Outcome

Chosen option: "One concept, the project, with two forms", because with one
concept there is one set of ids and one set of commands.

### Consequences

* Good, because there is one set of ids and one set of commands.
* Good, because the setup of a repository is defined once: a group lists the
  ids of repository projects, and two groups can share a member.
* Bad, because a group cannot contain another group, since every member must
  be a repository project.

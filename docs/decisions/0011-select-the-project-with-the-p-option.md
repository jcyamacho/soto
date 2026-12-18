---
status: accepted
date: 2026-12-18
---

# Select the project with the `-p` option

## Context and Problem Statement

Most commands act on one project, and a command often runs outside the
project, for example from the home directory or from an agent. How does the
user name the project on the command line?

## Considered Options

* The `-p` option
* An address such as `project:branch`
* Two positional arguments

## Decision Outcome

Chosen option: "The `-p` option", because the option is explicit, and a person
or an agent can guess it without reading the documentation.

### Consequences

* Good, because without `-p` soto uses the project of the current directory,
  so the option is needed only outside the project.

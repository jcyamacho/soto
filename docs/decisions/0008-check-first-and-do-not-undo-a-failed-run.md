---
status: accepted
date: 2026-12-18
---

# Check first, and do not undo a failed run

## Context and Problem Statement

`create` and `remove` change several repositories, and any step can fail
halfway, for example on a network error or a failed setup script. What does
soto do to avoid and to recover from a partial result?

## Considered Options

* Check first, and no automatic undo
* Automatic undo of a failed run

## Decision Outcome

Chosen option: "Check first, and no automatic undo", because an undo is code
that deletes, and it can fail too.

### Consequences

* Good, because the check step changes nothing and turns most failures into
  "nothing happened".
* Good, because both commands are written so that a second run completes the
  first one.
* Bad, because a failure in the execute step leaves the work that succeeded
  in place until the user runs the command again.

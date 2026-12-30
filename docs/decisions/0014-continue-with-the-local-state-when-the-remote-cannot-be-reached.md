---
status: accepted
date: 2026-12-30
---

# Continue with the local state when the remote cannot be reached

## Context and Problem Statement

`create` asks the remote for its default branch and for the branch that the
user names, and fetches both, so that new work starts from the current state
of the remote. People also work without a connection, for example on a train,
when a VPN is off, or when the host is down. Git still has the branches from
the last fetch. What does `create` do when it cannot reach the remote?

## Considered Options

* Continue with the local state and print a warning
* Fail, and let the user skip the contact with an option
* Continue with the local state without a message

## Decision Outcome

Chosen option: "Continue with the local state and print a warning", because
creating a workspace needs only data that Git has locally, and the warning
tells the user what can be wrong with the result.

### Consequences

* Good, because the same command works with and without a connection, for a
  person and for a coding agent.
* Good, because a group workspace can be created when the remote of only one
  member cannot be reached.
* Bad, because a new branch can start from an old commit, and a branch that
  somebody else pushed can be created again from the base.
* Bad, because Git does not report reliably why the contact failed, so a
  wrong address or missing access rights also lead to a warning and not to a
  failure.
* Bad, because a remote that gives no answer delays the command until a time
  limit ends the attempt.

## Pros and Cons of the Options

### Continue with the local state and print a warning

* Good, because the user does not have to know an option to work without a
  connection.
* Bad, because a program that reads only the exit code does not see that the
  state can be out of date.

### Fail, and let the user skip the contact with an option

* Good, because a workspace never starts from an old state by accident.
* Bad, because the most basic command fails although the local data is
  enough.

### Continue with the local state without a message

* Good, because the output is the same with and without a connection.
* Bad, because the user cannot know that the base can be out of date.

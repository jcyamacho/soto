---
status: accepted
date: 2026-12-18
---

# Let `remove` decide about branches without a question

## Context and Problem Statement

After `remove` deletes a worktree, the local branch can still hold commits
that exist nowhere else. People and coding agents run `remove`, and a group
workspace has one branch in each member. How does soto decide whether to
delete each branch?

## Considered Options

* Decide with fixed rules, without a question
* Ask the user about each branch

## Decision Outcome

Chosen option: "Decide with fixed rules, without a question", because a
question does not work for an agent, and a group would ask once for each
member.

### Consequences

* Good, because a person and an agent get the same behavior from the same
  command line.
* Neutral, because `--keep-branches` and `--delete-branches` replace the rules
  when the user wants another outcome.

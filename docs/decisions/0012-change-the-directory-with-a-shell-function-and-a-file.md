---
status: accepted
date: 2026-12-18
---

# Change the directory with a shell function and a file

## Context and Problem Statement

After `create` and `switch`, the user expects the shell to be in the
workspace. A program cannot change the directory of its parent shell. Scripts
and agents also read the workspace path from standard output. How does soto
change the directory of the shell?

## Considered Options

* A shell function that reads the destination from a file

## Decision Outcome

Chosen option: "A shell function that reads the destination from a file",
because a program cannot change the directory of its parent shell, and the
file keeps standard output free for the path.

### Consequences

* Good, because the same command works with and without the function: without
  it, `create` and `switch` still print the path.
* Bad, because the user must load the function from the startup file of the
  shell to get the change of directory.

## More Information

This record documents no alternatives.

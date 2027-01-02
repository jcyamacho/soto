---
status: accepted
date: 2027-01-02
---

# Add color and progress only on a terminal

## Context and Problem Statement

soto writes tables, report lines, and errors. A person reads them on a terminal,
and a script or a coding agent usually reads them through a pipe. Without color,
a person must read every word to find a workspace with uncommitted changes or a
repository that failed. Some commands also wait for remotes, for up to 30
seconds when a remote gives no answer, and a person cannot tell a command that
waits from one that hangs. How does soto present its output so that a person
understands it at a glance, and a program can still rely on it?

## Decision Drivers

* A person sees the state of each workspace and repository without reading every
  word.
* A person sees that soto is waiting, and for which repositories.
* A program gets the same plain text as a person, without control sequences.
* Git and SSH can ask for a password or a passphrase on the terminal while soto
  waits for them.

## Considered Options

* Add color and a temporary progress line only on a terminal
* Use a different layout on a terminal, drawn by a terminal interface library
* Write the same plain text everywhere

## Decision Outcome

Chosen option: "Add color and a temporary progress line only on a terminal",
because it helps a person and leaves the output that a program reads unchanged.

These rules apply:

* **Same text:** color never replaces a word. Without the color, the result and
  the report on a terminal are the same text as in a pipe.
* **Each stream decides for itself:** soto adds color to standard output or to
  standard error only when that stream is a terminal. A table that goes to a
  pipe is plain, also when the errors go to a terminal.
* **The user can turn color off:** soto adds no color when `NO_COLOR` has a
  value. On a terminal that does not support control sequences, soto adds
  neither color nor progress.
* **Colors of the terminal:** soto uses the basic ANSI colors, so the theme of
  the user decides how they look.
* **Progress is temporary:** the progress line goes to standard error, appears
  only when the wait is noticeable, and is erased before soto writes anything
  else.
* **Progress respects prompts:** the animation changes only the first character
  of the line and leaves the cursor in its place. A prompt of Git or SSH
  therefore stays readable, and so does what the user types there.

### Consequences

* Good, because states and failures are visible at a glance.
* Good, because a program that reads a pipe needs no option and no change.
* Good, because soto needs no new dependency.
* Bad, because a program that runs soto in a pseudo-terminal gets control
  sequences. It can set `NO_COLOR` and `TERM=dumb` to get plain text.
* Bad, because a prompt that starts on its own line can lose its first character
  to the animation.
* Bad, because the progress line cannot show the elapsed time. To update it,
  soto would have to write over text that can belong to a prompt.

### Confirmation

Tests will run commands with and without a terminal and check that:

* The output on a terminal is the plain output after the control sequences are
  removed.
* A stream that is not a terminal gets no control sequence.
* `NO_COLOR` turns off the color, and `TERM=dumb` turns off color and progress.
* The progress line appears only after a delay, and is erased at the end.

A prompt during the progress line will be checked on a pseudo-terminal by hand.

## Pros and Cons of the Options

### Add color and a temporary progress line only on a terminal

* Good, because the documented output format stays the same for every reader.
* Bad, because the appearance depends on where the output goes.

### Use a different layout on a terminal, drawn by a terminal interface library

* Good, because a layout with symbols, borders, and live updates can show more.
* Bad, because a person and a coding agent would see different text, so an
  instruction or an example would fit only one of them.
* Bad, because it adds dependencies for commands that are not interactive.

### Write the same plain text everywhere

* Good, because the output never depends on the environment.
* Bad, because a person gets no sign of a long wait and must read every word to
  find a failure.

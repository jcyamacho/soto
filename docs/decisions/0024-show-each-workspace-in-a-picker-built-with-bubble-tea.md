---
status: accepted
date: 2027-01-02
---

# Show each workspace in a picker built with Bubble Tea

## Context and Problem Statement

`soto switch` without a branch opens a picker of every workspace and source
repository. A picker that shows only names and paths does not help a person who
has many workspaces and does not remember what each one contains. The person must
leave the picker, run `soto list` or Git commands in several directories, and
open the picker again. How does soto help a person explore the workspaces before
they choose one?

## Decision Drivers

* A person sees which workspaces need attention at a glance, and what is in one of
  them without leaving the picker.
* The eyes of the person move as little as possible between the selected row and
  its description.
* The picker opens at once, because people change workspaces many times a day.
* Everything that changes a workspace stays available to a coding agent with the
  same behavior.
* soto maintains little code that draws on a terminal.

## Considered Options

* Write a picker with Bubble Tea
* Use go-fuzzyfinder with its preview panel
* Add a full-screen interface that also creates and removes workspaces

## Decision Outcome

Chosen option: "Write a picker with Bubble Tea", because it is the only option
that shows the state of every workspace, opens at once, and lets soto choose the
layout.

These rules apply:

* **The list starts at the top, next to the panel.** The selected row and its
  description are close to each other. A terminal that is too narrow for both
  shows only the list.
* **Each row shows its state.** soto opens the picker first and reads the entries
  in the background. A row gets its state, with color, when Git answers.
* **Reading never blocks the keys.** The person can move, type, choose, or leave
  while Git still works. soto stops the remaining work when the picker closes.
* **The picker only informs.** It does one thing, which is to choose a directory.
* **The picker knows nothing about Git.** It receives the entries and a function
  that describes one of them, so the library stays in one place.

### Consequences

* Good, because a person can compare all workspaces and look into several of them
  with a single command.
* Good, because the state of the picker changes only in functions without input
  or output, so tests can check the keys and the layout without a terminal.
* Bad, because soto maintains the layout, the keys, and the filter of the picker.
* Bad, because Bubble Tea and its companion libraries add more dependencies than
  the library for a fuzzy finder.
* Bad, because every use of the picker runs several Git commands for each
  workspace, also when the person already knows which one to enter.

### Confirmation

Tests will check the description of each kind of entry with real repositories.
Other tests will send keys and results to the picker and check the rows that it
shows. The drawing will be checked by hand on a pseudo-terminal.

## Pros and Cons of the Options

### Write a picker with Bubble Tea

* Good, because rows and panel can change while the picker is open.
* Good, because the library handles input, resizing, and drawing.
* Bad, because soto must combine these parts into a picker itself.

### Use go-fuzzyfinder with its preview panel

* Good, because it needs very little code.
* Bad, because the list is always at the bottom of the screen, and the panel is
  read from the top. The eyes cross the whole screen for every entry.
* Bad, because it cannot change a row after it is drawn. To show the state in each
  row, soto must read every state before the picker opens. For 30 workspaces of
  repositories with 2000 files each, this took about 0.8 seconds.
* Bad, because all rows have the same color, and the panel always takes half of
  the width.

### Add a full-screen interface that also creates and removes workspaces

* Good, because a person can review and remove several workspaces in one place.
* Bad, because it is a second way to do what the commands do, and a coding agent
  cannot use it.
* Bad, because one key press could delete a workspace, and soto never asks for
  confirmation.

## More Information

[Let `remove` decide about branches without a question](0009-let-remove-decide-about-branches-without-a-question.md)
explains why soto does not ask for confirmation.

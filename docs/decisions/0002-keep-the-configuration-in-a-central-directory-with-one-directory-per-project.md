---
status: accepted
date: 2026-12-18
---

# Keep the configuration in a central directory with one directory per project

## Context and Problem Statement

soto needs the settings of every project: its path or members, its remote and
base, its setup script, and its linked files. A command can act on a project
from any directory with `-p`. Where does the configuration live?

## Considered Options

* A central config directory with one directory for each project
* A configuration inside the directory of the repository
* A single config file

## Decision Outcome

Chosen option: "A central config directory with one directory for each
project", because a configuration inside a directory that the user must enter
cannot start a workspace from another directory, and a single config file
would make soto rewrite a file that the user also edits.

### Consequences

* Good, because a workspace can start from any directory.
* Good, because soto creates files only for a new project and never changes
  or deletes an existing file.
* Good, because the name of a project directory is the project id, so the
  file system keeps ids unique.
* Good, because the directory holds only plain files, which the user can keep
  under version control.
* Bad, because the user changes or unregisters a project by editing or
  deleting its files by hand.

---
status: accepted
date: 2027-01-01
---

# Open the config directory in the editor with `soto config`

## Context and Problem Statement

soto never changes an existing file in the config directory, so the user
changes a setting or unregisters a project by hand. To do so, the user must
know where the directory is, and environment variables can move it. How does
soto help a user who wants to edit the configuration?

## Considered Options

* A command that opens the config directory in the editor
* A command that prints the path of the config directory
* A command that opens the settings file of one project
* Commands that read and write single settings

## Decision Outcome

Chosen option: "A command that opens the config directory in the editor",
because it gives access to every file of the configuration in one step, and
soto still never rewrites a file of the user.

The command finds the directory without reading the settings files, because a
user needs it most when one of them is invalid. When the directory does not
exist, the command creates it empty.

### Consequences

* Good, because the user does not have to know the location of the directory.
* Good, because the command can open a configuration that makes other commands
  fail.
* Bad, because some editors cannot open a directory. A user of such an editor
  still has to open the files by their paths.

## Pros and Cons of the Options

### A command that opens the config directory in the editor

* Good, because it also covers the files that no other command opens, such as
  the global settings and the linked files of a group project.
* Bad, because it depends on the editor to show a directory.

### A command that prints the path of the config directory

* Good, because it works with every editor and in scripts.
* Bad, because the user has to combine it with another command to edit
  anything.

### A command that opens the settings file of one project

* Good, because every editor can open a file.
* Bad, because it does not cover the global settings and the linked files.

### Commands that read and write single settings

* Good, because the user does not have to know the format of the files.
* Bad, because soto would rewrite files that the user also edits.

## More Information

* [Keep the configuration in a central directory with one directory per project](0002-keep-the-configuration-in-a-central-directory-with-one-directory-per-project.md)
  gives the reason why the user edits the files by hand.

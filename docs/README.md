# soto documentation

These documents describe how soto works and how its code is organized. The
[README](../README.md) of the repository shows how to install and start.

## Use soto

- [Concepts](concepts.md) defines projects, workspaces, and the workspace
  layout. It also explains how soto selects the project of a command and how
  it registers projects.
- [Commands](commands.md) describes what each command checks, changes, and
  prints, and lists the exit codes and the safety rules.
- [Configuration](configuration.md) describes the config directory, the
  settings files, the linked files of a group project, and the environment
  variables.
- [Setup and teardown scripts](scripts.md) describes when the scripts of a
  project run, what they receive, and what happens when they fail.

## Develop soto

- [Product](product.md) explains why soto exists, the principles that every
  change keeps, and what is out of scope.
- [Architecture](architecture.md) describes the packages, the Git commands
  that soto runs, and the rules for errors and checks.
- [Development](development.md) describes the checks, the tests, the
  dependencies, the website, and the release process.
- [Decisions](decisions/README.md) records each design decision with its
  context, the options that were considered, and the reason for the choice.

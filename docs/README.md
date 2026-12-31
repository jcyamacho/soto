# soto documentation

These documents describe how soto works and how its code is organized. The
[README](../README.md) of the repository shows how to install and start.

- [Product](product.md) explains why soto exists, the principles that every
  change keeps, and what is out of scope.
- [Concepts](concepts.md) defines projects, workspaces, and the workspace
  layout. It also explains how soto selects the project of a command and how
  it registers projects.
- [Configuration](configuration.md) describes the config directory, the
  settings files, setup and teardown scripts, and the linked files of a group
  project.
- [Commands](commands.md) describes what each command checks, changes, and
  prints, and lists the exit codes and the safety rules.
- [Architecture](architecture.md) describes the packages, the Git commands
  that soto runs, the tests, and the release process.
- [Decisions](decisions/README.md) records each design decision with its
  context, the options that were considered, and the reason for the choice.

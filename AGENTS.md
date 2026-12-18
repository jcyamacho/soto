# Agent instructions

soto is a Go command-line tool that manages Git worktrees as workspaces.

## Sources to consult

The `docs/` directory describes the current behavior and design. Before you
edit code, read the document that owns your change and follow it:

- `docs/commands.md` when you change what a command checks, changes, prints,
  or returns. It owns the steps of each command, the content of standard
  output and standard error, the exit codes, and the safety rules.
- `docs/concepts.md` when you change the workspace layout, how soto selects
  the project of a command, or how it registers projects.
- `docs/configuration.md` when you change the config directory, the settings
  files, setup scripts, linked files, or an environment variable.
- `docs/architecture.md` when you add a Git operation, move a responsibility
  to another package, add a dependency, or add tests. It owns the package
  responsibilities, the Git commands that soto runs with the errors they
  prevent, and the test approach.
- `docs/decisions/` when you make or change a design decision. Each decision
  has one record in the MADR 4.0.0 format, and `docs/architecture.md` lists
  them. A decision comes before the documents and the code that follow from
  it, and they can change without the decision changing. A record may
  describe code patterns or structure, but never links to or names
  `README.md`, `docs/`, or files of the code; those may link to records.

## Obligations

- Treat the safety rules in `docs/commands.md` as invariants. Change one only
  when the user asks for that change explicitly.
- When a change alters behavior that `README.md` or a document in `docs/`
  describes, update that document in the same change.
- Write code, comments, and documentation in English.

## Validation

Install the pinned tools once with `mise install`. After a code change, run
`mise run check` from the repository root. It runs the linter, the tests with
the race detector, and the build. It must pass before you report the change
as complete.

- The tests do not execute the shell functions in `internal/cli/shell`, and
  they do not draw the picker of `soto switch` on a terminal. After a change
  to either, run it in the real shell or terminal. If you cannot, report it
  as unverified.

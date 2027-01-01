# Agent instructions

soto is a Go command-line tool that gives each branch its own directory, called
a workspace. A workspace is one Git worktree, or one worktree in each of
several repositories that change together. People and coding agents use the
same commands.

soto manages the worktrees, not the work inside them. Building, committing,
merging, and pushing belong to Git and to the tools of the user.

## Before you change something

Read the document that owns your change, and follow it:

- **A new command, option, or output format:** `docs/product.md`. It owns the
  purpose, the principles, and the scope. If the change is out of scope, not
  supported today, or breaks a principle, say so and ask before you write code.
- **A design decision:** `docs/decisions/README.md`. Write the record before
  the code.
- **What a command checks, changes, prints, or returns:** `docs/commands.md`.
  It owns the steps of each command, the output, the exit codes, and the safety
  rules.
- **The workspace layout, project selection, or registration:**
  `docs/concepts.md`.
- **The config directory, the settings files, linked files, or environment
  variables:** `docs/configuration.md`.
- **Setup and teardown scripts:** `docs/scripts.md`. It owns when they run, what
  they receive, and what happens when they fail.
- **Any code in `internal/`:** in `docs/architecture.md`, the section of the
  package and "Check first, then act". They own the package responsibilities
  and the rules for errors, states, and checks. Read these sections too when
  they apply:
  - "How soto uses Git" for a Git operation
  - "Command line" for an error message or an exit code
- **A new module, a test, a linter rule, the website, or the release process:**
  `docs/development.md`.

## Rules

- Treat the safety rules in `docs/commands.md` as invariants. Change one only
  when the user asks for that change explicitly.
- When a change alters behavior or design that `README.md` or a document in
  `docs/` describes, update that document in the same change.
- Write code, comments, and documentation in English.
- Write commit messages as Conventional Commits. The release notes filter
  commits by type.

## Validation

Install the pinned tools once with `mise install`. After a code change,
`mise run check` must pass before you report the change as complete. If mise
cannot run, run the commands of its three tasks, which "Checks" in
`docs/development.md` lists, and say so.

After a change to `README.md`, `docs/`, or `site/`, `mise run site:check` must
also pass.

The tests do not execute the shell functions in `internal/cli/shell`, and they
do not draw the picker of `soto switch` on a terminal. After a change to
either, run it in the real shell or terminal. If you cannot, report it as
unverified.

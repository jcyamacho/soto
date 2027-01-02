# Configuration

soto reads its configuration from plain files in one directory. It has no
database and no state file.

## Config directory

soto uses the first of these locations that is set:

1. `$SOTO_CONFIG_DIR`
2. `$XDG_CONFIG_HOME/soto`
3. `~/.config/soto`

The value of either variable must be an absolute path or start with `~`. Any
other value is an error.

```text
~/.config/soto/
  config.toml              optional global settings
  projects/
    api/
      project.toml         path = "~/code/api"
      setup                optional setup script
      teardown             optional teardown script
    checkout/
      project.toml         members = ["api", "web"]
      setup                optional setup script of the group
      teardown             optional teardown script of the group
      files/
        AGENTS.md          linked into every workspace of "checkout"
```

The name of a project directory is the project id. The file system therefore
guarantees that ids are unique. [Setup and teardown scripts](scripts.md)
describes the files `setup` and `teardown`.

soto creates files in this directory in two cases: when it registers a
project, and when `soto project setup` or `soto project teardown` creates a
missing script. soto never changes or deletes an existing file. To change a
project, edit its files. To unregister a project, delete its directory.

`soto config` opens the directory in an editor, also when a settings file is
invalid. If the directory does not exist, the command creates it empty.

Because the directory contains only plain files, a user can keep it under
version control.

## `config.toml`

| Key              | Default  | Meaning                             |
| ---------------- | -------- | ----------------------------------- |
| `workspace_root` | `~/soto` | Directory that holds all workspaces |

The environment variable `SOTO_WORKSPACE_ROOT` overrides `workspace_root`. Any
unknown key is an error, and every command that reads the configuration fails
until the file is correct.

## `project.toml`

A repository project:

```toml
path = "~/code/api"

# Optional
remote = "origin"           # remote that soto fetches from. Default: see below
base = "main"               # base for new branches. Default: remote's default
workspace_root = "~/work"   # where soto creates the workspaces of this project
```

A group project:

```toml
members = ["api", "web"]

# Optional
workspace_root = "~/work"   # where soto creates the workspaces of this project
```

Rules:

- A project has `path` or `members`, and never both.
- `path` is the location of the existing repository. It must be the main
  worktree of the repository. A linked worktree and a bare repository are not
  accepted. soto checks this when a command uses the repository.
- `workspace_root` replaces the global workspace root for that project only.
- `path` and `workspace_root` must be absolute or start with `~`. A relative
  path is an error.
- `remote` is the name of a remote of the repository.
  [The remote of a repository](commands.md#the-remote-of-a-repository) explains
  which remote soto uses without this key.
- `base` is the name of a branch on the remote, without the remote name.
  Without it, a new branch starts from the default branch of the remote. In a
  repository that [uses no remote](commands.md#the-remote-of-a-repository),
  `base` is the name of a local branch, and its default is the branch that is
  checked out in the source repository. `soto create` fails when it needs the
  base and the remote no longer has that branch.
- `members` must contain at least one id, and no id twice. The order of
  `members` is the order in which soto processes the repositories.
- Every member must be the id of a registered repository project.
- A group project accepts only `members` and `workspace_root`.
- The key `url` is reserved. soto accepts it in a repository project and
  ignores it.
- Any other unknown key is an error.

### Invalid configuration

A project is invalid when its directory name is not a valid id, when its
`project.toml` is missing or breaks a rule above, or when a member is not a
registered repository project or is itself invalid.

A command that needs an invalid project fails with exit code 1, and names the
file and the rule. `soto project list` still runs and marks the project as
`invalid`. `soto list` without `-p` skips invalid projects.

## Linked files of a group project

A group project has a directory named `files` in its project directory.
`soto project add` creates it empty. If the directory is missing, for example in
a project that the user wrote by hand, the user can create it.

When soto creates or completes a workspace of the group project, it creates a
symbolic link in the workspace directory for every entry directly inside
`files`. An entry that is a directory is linked as one directory.

The typical use is an `AGENTS.md` file that explains how the member
repositories relate. Because the workspace contains a link and not a copy, an
edit made in any workspace changes the one file in the `files` directory.

soto never replaces an existing file. If the destination exists and is not
that link, soto leaves it unchanged and prints a warning.

soto does not use a `files` directory in a repository project. A link inside a
worktree would appear to Git as an untracked file. Use the
[setup script](scripts.md#setup-script) for that case.

Some search tools do not follow symbolic links when they search a directory. For
example, ripgrep skips them by default. A linked `AGENTS.md` is readable by its
path but can be absent from search results.

## Environment variables

| Variable              | Used for                                                     |
| --------------------- | ------------------------------------------------------------ |
| `SOTO_CONFIG_DIR`     | Location of the config directory                             |
| `XDG_CONFIG_HOME`     | Parent of the default config directory                       |
| `SOTO_WORKSPACE_ROOT` | Overrides `workspace_root` of `config.toml`                  |
| `SOTO_CD_FILE`        | File that receives the destination directory                 |
| `VISUAL`, `EDITOR`    | Editor of `soto config` and `soto project setup`, `teardown` |
| `NO_COLOR`            | Turns color off when it has a value                          |
| `TERM`                | `dumb` turns off color and the progress line                 |

The shell function sets `SOTO_CD_FILE`. See
[Commands](commands.md#soto-shell-init). soto sets
[other variables](scripts.md#rules-for-every-script) for the setup and teardown
scripts.

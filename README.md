# soto

`soto` is a command-line tool for working on several Git branches at the same
time. It gives each branch its own directory, called a workspace. A workspace
holds one Git worktree, or one worktree in each of several repositories that
change together.

soto finds the base of a new branch, creates the worktrees, and runs your setup
scripts. `soto remove` then runs your teardown scripts, and removes the
worktrees and the branches that lose no change.

"Soto" is the Spanish word for a small grove. A workspace is a small group of
worktrees.

```console
$ cd ~/code/api
$ soto create fix-login
registered project "api" at ~/code/api
api  created  fix-login from origin/main
~/soto/api/fix-login

$ soto project add --id checkout --member api --member web
$ soto create -p checkout promo-codes
api  created  promo-codes from origin/main
web  tracked  promo-codes from origin/promo-codes
~/soto/checkout/promo-codes
```

[Product](docs/product.md) explains the purpose, the principles, and the scope
of soto. The technical documentation is in [docs](docs/README.md).

## Install

soto needs Git 2.38 or later, and runs on macOS and Linux.

Install the latest release with Homebrew:

```sh
brew install jcyamacho/tap/soto
```

Or install with Go:

```sh
go install github.com/jcyamacho/soto@latest
```

## Shell integration

A program cannot change the directory of the shell that started it. Load the
shell function so that `soto create` and `soto switch` change directory, and
to get completions:

```sh
eval "$(soto shell init zsh)"     # zsh, after compinit
eval "$(soto shell init bash)"    # bash
soto shell init fish | source     # fish
```

Without the function, every command still works. `create` and `switch` print
the destination path, so a script or an agent can run
`cd "$(soto create fix-login)"`.

## Commands

| Command                                 | What it does                                           |
| --------------------------------------- | ------------------------------------------------------ |
| `soto create <branch>`                  | Creates the workspace of a branch, or completes it     |
| `soto switch [<branch>]`                | Changes to a workspace, or opens a picker              |
| `soto remove <branch>...`               | Removes workspaces, and branches that lose no change   |
| `soto list`                             | Lists workspaces with their state                      |
| `soto exec [<branch>] -- <command>`     | Runs a command in every worktree of a workspace        |
| `soto project add [--id <id>] [<path>]` | Registers a repository project                         |
| `soto project add --id <id> --member …` | Registers a group project                              |
| `soto project list`                     | Lists the registered projects                          |
| `soto project setup`                    | Edits the setup script of a repository project         |
| `soto project teardown`                 | Edits the teardown script of a repository project      |
| `soto shell init <zsh\|bash\|fish>`     | Prints the shell function and the completions          |

Every command that acts on a project takes `-p <project>`. Without it, soto
uses the project of the current directory: the workspace that contains it, or
the registered repository that contains it. `soto create` also registers the
current repository when no project has it.

Standard output carries only the result that another program can use: the
workspace path, a table, or the output of the command that `exec` runs.
Reports go to standard error. The exit code is 0 on success, 1 when a check, a
repository, a script, or a command failed, and 2 when the command line is
invalid.

## Layout

```text
<workspace-root>/<project>/<branch>             repository project
<workspace-root>/<project>/<branch>/<member>    group project
```

The workspace root is `~/soto`. In the directory name, soto replaces each `/`
of the branch name with `-`.

## Configuration

soto reads plain files from `$SOTO_CONFIG_DIR`, `$XDG_CONFIG_HOME/soto`, or
`~/.config/soto`. It creates the directory of a new project and never changes
or deletes an existing file.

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
      files/
        AGENTS.md          linked into every workspace of "checkout"
```

`config.toml`:

```toml
workspace_root = "~/soto"   # SOTO_WORKSPACE_ROOT overrides it
```

`project.toml` of a repository project:

```toml
path = "~/code/api"

# Optional
remote = "origin"           # remote that soto fetches from
base = "main"               # base for new branches. Default: remote's default
workspace_root = "~/work"   # where soto creates the workspaces of this project
```

`project.toml` of a group project:

```toml
members = ["api", "web"]

# Optional
workspace_root = "~/work"
```

To change a project, edit its files. To unregister a project, delete its
directory.

### Setup script

A repository project can have an executable file named `setup` in its project
directory. soto runs it inside each new worktree of that project, with the
variables `SOTO_PROJECT`, `SOTO_BRANCH`, `SOTO_SOURCE`, `SOTO_WORKTREE`, and
`SOTO_WORKSPACE`. `soto project setup` creates the script from a template and
opens it in `$VISUAL` or `$EDITOR`. If the script fails, run it again with
`soto create --setup <branch>`.

### Teardown script

An executable file named `teardown`, next to `setup`, undoes what the setup left
outside the worktree, such as running containers. `soto remove` runs it with the
same variables before it deletes each worktree of that project. If the script
fails, soto keeps the worktree. Run `soto remove` again, or pass `--no-teardown`
to remove the worktree without the script. `soto project teardown` creates the
script from a template and opens it in the editor.

soto runs both scripts only from the config directory, never a script that comes
from a repository.

## Development

```sh
mise install      # install the pinned tools, once
mise run check    # lint, test, and build
```

The tests run soto against real Git repositories in temporary directories,
with local bare repositories as remotes.

## Release

Create and push the next version tag from a clean `main`:

```sh
mise run release patch    # or minor, major
```

The task computes the next version from the existing tags, runs the checks,
and pushes an annotated tag. The tag starts the release workflow, which runs
the checks again, builds the binaries with GoReleaser, publishes a GitHub
Release, and updates the `soto` formula in `jcyamacho/homebrew-tap`.

The repository needs a `TAP_GITHUB_TOKEN` secret with write access to
`jcyamacho/homebrew-tap`, and the tap needs a `Formula/soto.rb` formula for
the workflow to update.

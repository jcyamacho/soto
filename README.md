# soto

soto lets you work on several Git branches at the same time. Each branch gets
its own directory, so you can start something new without stashing changes or
switching branches.

```console
$ cd ~/code/api
$ soto create fix-login
registered project "api" at ~/code/api
api  created  fix-login from origin/main
/home/me/soto/api/api-fix-login
```

`~/soto/api/api-fix-login` now contains the code of `api` on the new branch
`fix-login`. The original directory, `~/code/api`, stays as it was.

This helps when:

- You are in the middle of a feature and have to fix a bug.
- Several coding agents work on the same repository, each on its own branch.
- One change needs the same branch in several repositories.

## What soto adds to `git worktree`

A Git worktree is an extra directory where a repository has another branch
checked out. soto creates worktrees too, and does the work around them:

- **Starts from the latest code.** soto fetches the base branch before it
  creates a new branch. Without a connection, it uses what you have locally.
- **Puts every new branch in a predictable place,** such as
  `~/soto/api/api-fix-login`.
- **Works with the worktrees that you already have,** also when Git or another
  tool created them.
- **Prepares the directory.** Your setup script can install dependencies or
  link your `.env` file.
- **Removes without losing work.** soto refuses to remove uncommitted changes,
  and keeps a branch that is not merged or pushed.
- **Handles several repositories** with one command.

soto does not commit, merge, or push. You do that with Git, as always.

## Install

soto runs on macOS and Linux, and needs Git 2.38 or later.

```sh
brew install jcyamacho/tap/soto
```

Or, with Go:

```sh
go install github.com/jcyamacho/soto@latest
```

Then add the line for your shell to its startup file, and open a new terminal:

```sh
eval "$(soto shell init zsh)"     # ~/.zshrc, after compinit
eval "$(soto shell init bash)"    # ~/.bashrc
soto shell init fish | source     # ~/.config/fish/config.fish
```

With this line, `soto create` and `soto switch` take you to the new directory,
and the Tab key completes commands and branches.

## First steps

**1. Create a workspace.** A workspace is the directory of one branch.

```sh
cd ~/code/api
soto create fix-login
```

You are now in `~/soto/api/api-fix-login`. If the branch already exists, locally
or on the remote, soto uses it. Otherwise soto creates it.

The first time, soto also registers the repository as a project, with the name
of its directory. You do not have to configure anything.

**2. Work as always.** Edit, commit, and push with your usual tools.

**3. Move between workspaces.**

```console
$ soto create new-search
$ soto list
PROJECT  BRANCH      STATE  PATH
api      fix-login   dirty  /home/me/soto/api/api-fix-login
api      new-search  clean  /home/me/soto/api/api-new-search
$ soto switch fix-login
```

`dirty` means that the workspace has uncommitted changes. `soto switch` without
a branch lets you choose from a list, which shows the state, the changes, and the
last commits of each workspace.

**4. Remove the workspace when you finish.**

```console
$ soto remove fix-login
api  removed  fix-login, branch deleted
```

If you are inside the workspace, your shell then changes to the source
repository, here `~/code/api`.

If the workspace has uncommitted changes, soto stops and removes nothing. If the
branch has changes that are not merged or pushed, soto removes the directory and
keeps the branch.

Removing a workspace also deletes the files that Git ignores, such as a local
database.

`soto list` shows a workspace as `merged` when its work is already in the base
branch, as far as your last fetch knows. soto recognizes merge commits, squashes,
and rebases, but not a fast-forward merge. To remove several finished workspaces,
pass all their branches:

```sh
soto remove fix-login new-search
```

## Use the worktrees that you already have

If a repository already has worktrees, register it:

```sh
soto project add ~/code/api
```

Every worktree of the repository that is on a branch is now a workspace, in the
directory where it is. `soto list` shows it, and `soto switch`, `soto exec`, and
`soto remove` work with it. The same is true for the worktrees that you or a
coding agent add later without soto.

`soto remove` never deletes the original repository. It also keeps a worktree
that is locked with `git worktree lock`.

## Work on several repositories together

Sometimes one change needs the same branch in several repositories, for example
in `api` and `web`. Register each repository, and then a group that contains
them:

```sh
soto project add ~/code/api
soto project add ~/code/web
soto project add --id checkout --member api --member web
```

Skip a repository that you already used with `soto create`, because soto
registered it then.

Now one command creates the branch in both. The option `-p` selects the project:

```sh
soto create -p checkout promo-codes
```

```text
~/soto/checkout/checkout-promo-codes/
  api/    the repository api, on the branch promo-codes
  web/    the repository web, on the branch promo-codes
```

Inside the workspace, `soto exec` runs a command in every repository:

```sh
soto exec -- git status --short
```

`soto remove -p checkout promo-codes` removes the workspace.

## Prepare and clean up automatically

A new workspace has only the files that are in Git. It has no installed
dependencies and no `.env` file. A setup script can add them:

```sh
soto project setup
```

This command opens the script of the current project in your editor (`$VISUAL` or
`$EDITOR`). The first time, it contains examples that you can enable. A short
script looks like this:

```sh
#!/bin/sh
ln -sf "$SOTO_SOURCE/.env" .env    # SOTO_SOURCE is the original directory
npm ci
```

From then on, `soto create` runs it in each new workspace of the project.

If your setup starts something outside the workspace, such as containers or a
database, add a teardown script with `soto project teardown`. `soto remove` runs
it before it deletes the directory.

A group of repositories can have its own scripts too, for steps that belong to
no single repository, such as starting containers that all of them use. Run
`soto project setup -p checkout`. The scripts of each repository still run.

When a script fails:

- **Setup:** the workspace stays. Run the script again with
  `soto create --setup <branch>`.
- **Teardown:** soto keeps the directory. Run `soto remove <branch>` again, or
  add `--no-teardown` to skip the script.

Both scripts are in your own configuration directory. soto never runs a script
that comes from a repository.

## Commands

| Command                              | What it does                         |
| ------------------------------------ | ------------------------------------ |
| `soto create <branch>`               | Creates a workspace and goes to it   |
| `soto switch [<branch>]`             | Goes to a workspace                  |
| `soto list`                          | Lists the workspaces of all projects |
| `soto exec [<branch>] -- <command>`  | Runs a command in a workspace        |
| `soto remove <branch>...`            | Removes workspaces                   |
| `soto project add [<path>]`          | Registers a repository               |
| `soto project add --id … --member …` | Registers a group of repositories    |
| `soto project list`                  | Lists the projects                   |
| `soto project setup`                 | Edits the setup script               |
| `soto project teardown`              | Edits the teardown script            |
| `soto config`                        | Opens the configuration directory    |
| `soto shell init <zsh\|bash\|fish>`  | Prints the code for your shell       |

soto uses the project of the current directory. To use another one, pass
`-p <project>`. Add `--help` to a command to see all its options.

## Use soto from scripts and coding agents

- soto never asks for confirmation.
- Standard output has only the result, such as the path of the workspace.
  Reports and errors go to standard error.
- The exit code is 0 on success, 1 when something failed, and 2 when the command
  line is wrong.

The commands also work without the line in the startup file. A script then
changes directory itself:

```sh
cd "$(soto create fix-login)"
```

The script must also leave a workspace before it runs `soto remove` for it.

## Configuration

soto works without configuration. To change something, run `soto config`. It
opens the directory `~/.config/soto` in your editor (`$VISUAL` or `$EDITOR`):

```text
~/.config/soto/
  config.toml            where soto puts the workspaces (~/soto by default)
  projects/
    api/
      project.toml       path of the repository, its remote, and its base branch
      setup              setup script
      teardown           teardown script
    checkout/
      project.toml       repositories of the group
      setup              setup script of the group
      teardown           teardown script of the group
      files/             files that soto links into each workspace of the group
```

To unregister a project, delete its directory in `projects/`. This does not
delete the repository. [Configuration](docs/configuration.md) describes every
setting.

## Learn more

- [Product](docs/product.md): the purpose of soto, its principles, and what it
  does not do
- [Commands](docs/commands.md): what each command checks and changes, step by
  step
- [Configuration](docs/configuration.md): settings, linked files, and
  environment variables
- [Setup and teardown scripts](docs/scripts.md): when they run, what they
  receive, and what happens when they fail
- [All documents](docs/README.md), including the architecture and the design
  decisions

## Development

```sh
mise install      # install the pinned tools, once
mise run check    # lint, test, and build
```

[Development](docs/development.md) describes the checks, the tests, and how to
publish a release. [Architecture](docs/architecture.md) describes the code.

"Soto" is the Spanish word for a small group of trees.

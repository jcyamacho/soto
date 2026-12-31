#!/bin/sh
# Teardown script for worktrees of this project.
# "soto remove" runs it inside each worktree before it deletes the worktree. If
# it fails, the worktree stays, and the next "soto remove" runs it again. Every
# step must therefore also work when there is nothing to undo.
#
#   SOTO_SOURCE     the source repository
#   SOTO_WORKTREE   the worktree, which is the current directory
#   SOTO_WORKSPACE  the workspace directory
#   SOTO_PROJECT    the project id
#   SOTO_BRANCH     the branch
set -e

# Stop the containers of the worktree and delete their volumes. Start them with
# the same name. Without a name, Compose uses the name of the directory, which
# worktrees of other workspaces can have too.
# name=$(printf '%s' "$SOTO_PROJECT-$SOTO_BRANCH" | tr '[:upper:]' '[:lower:]' | tr -c 'a-z0-9_-' '-')
# docker compose --project-name "$name" down --volumes

# Delete the database of the branch.
# dropdb --if-exists "$SOTO_PROJECT-$SOTO_BRANCH"

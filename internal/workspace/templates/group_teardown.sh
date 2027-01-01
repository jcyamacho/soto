#!/usr/bin/env bash
# Teardown script for workspaces of this group project.
# "soto remove" runs it once in each workspace, before the teardown scripts of
# the members and before it deletes a worktree. If it fails, the whole workspace
# stays. The next "soto remove" runs it again, so every step must also work when
# there is nothing to undo, or when a member is already gone.
#
#   SOTO_WORKSPACE  the workspace directory, which is the current directory
#   SOTO_PROJECT    the id of the group project
#   SOTO_BRANCH     the branch
#
# Do not create files in the current directory, because soto cannot delete it
# then.
set -e

# === Stop the shared containers and delete their volumes ===
# Start them with the same name in the setup script.

# name=$(printf '%s' "$SOTO_PROJECT-$SOTO_BRANCH" | tr '[:upper:]' '[:lower:]' | tr -c 'a-z0-9_-' '-')
# if [ -f api/compose.yaml ]; then
#   docker compose --project-name "$name" --file api/compose.yaml down --volumes
# fi

# === Delete the database of the branch ===

# dropdb --if-exists "$SOTO_PROJECT-$SOTO_BRANCH"

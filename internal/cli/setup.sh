#!/bin/sh
# Setup script for new worktrees of this project.
# soto runs it inside each new worktree.
#
#   SOTO_SOURCE     the source repository
#   SOTO_WORKTREE   the new worktree, which is the current directory
#   SOTO_WORKSPACE  the workspace directory
#   SOTO_PROJECT    the project id
#   SOTO_BRANCH     the branch
set -e

# Link files that Git ignores, so that all worktrees share one copy.
# for file in .env .envrc; do
#   if [ -e "$SOTO_SOURCE/$file" ]; then
#     ln -s "$SOTO_SOURCE/$file" "$file"
#   fi
# done

# Copy files that each worktree changes separately.
# if [ -e "$SOTO_SOURCE/.env.local" ]; then
#   cp "$SOTO_SOURCE/.env.local" .env.local
# fi

# Install dependencies.
# npm ci

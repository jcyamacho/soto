#!/bin/sh
# Setup script for new worktrees of this project.
# soto runs it inside each new worktree. "soto create --setup" runs it again, so
# every step must also work in a worktree that is already set up.
#
#   SOTO_SOURCE     the source repository
#   SOTO_WORKTREE   the new worktree, which is the current directory
#   SOTO_WORKSPACE  the workspace directory
#   SOTO_PROJECT    the project id
#   SOTO_BRANCH     the branch
#
# "soto project teardown" edits the script that undoes what these steps leave
# outside the worktree, such as running containers.
set -e

# Link ignored files that exist in the source repository. All worktrees share
# one copy, so a change applies to every worktree.
# for file in .claude/settings.local.json .env .envrc config/master.key; do
#   if [ -f "$SOTO_SOURCE/$file" ] && [ ! -e "$file" ]; then
#     mkdir -p "$(dirname "$file")"
#     ln -sf "$SOTO_SOURCE/$file" "$file"
#   fi
# done

# Allow the linked .envrc. direnv allows each path separately, so it blocks the
# link in a new worktree.
# if [ -L .envrc ]; then
#   direnv allow
# fi

# Copy ignored files that each worktree changes separately.
# for file in .env.local .env.development.local; do
#   if [ -f "$SOTO_SOURCE/$file" ] && [ ! -e "$file" ]; then
#     mkdir -p "$(dirname "$file")"
#     cp "$SOTO_SOURCE/$file" "$file"
#   fi
# done

# Link ignored directories that exist in the source repository. Git ignores such
# a link only when the rule in .gitignore has no "/" at the end.
# for dir in data models; do
#   if [ -d "$SOTO_SOURCE/$dir" ] && [ ! -e "$dir" ]; then
#     mkdir -p "$(dirname "$dir")"
#     ln -sf "$SOTO_SOURCE/$dir" "$dir"
#   fi
# done

# Install dependencies.
# npm ci
# pnpm install --frozen-lockfile
# bun install --frozen-lockfile
# uv sync --locked
# go mod download
# cargo fetch --locked
# dotnet restore

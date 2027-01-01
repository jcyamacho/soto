#!/usr/bin/env bash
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

# === Link ignored files and directories (one shared copy) ===

# paths_to_link=(
#   .claude/settings.local.json
#   .env
#   .envrc
#   config/master.key
#   data # .gitignore needs "data", because "data/" does not match a link
# )
# for path in "${paths_to_link[@]}"; do
#   if [ -e "$SOTO_SOURCE/$path" ] && [ ! -e "$path" ]; then
#     mkdir -p "$(dirname "$path")"
#     ln -sf "$SOTO_SOURCE/$path" "$path"
#   fi
# done

# === Allow the linked .envrc (direnv blocks it in a new worktree) ===

# if [ -L .envrc ]; then
#   direnv allow
# fi

# === Copy ignored files and directories (one copy per worktree) ===

# paths_to_copy=(
#   .env.local
#   .env.development.local
#   storage
# )
# for path in "${paths_to_copy[@]}"; do
#   if [ -e "$SOTO_SOURCE/$path" ] && [ ! -e "$path" ]; then
#     mkdir -p "$(dirname "$path")"
#     cp -RH "$SOTO_SOURCE/$path" "$path"
#   fi
# done

# === Install dependencies ===

# npm ci
# pnpm install --frozen-lockfile
# bun install --frozen-lockfile
# vp install --frozen-lockfile
# uv sync --locked
# go mod download
# cargo fetch --locked
# dotnet restore

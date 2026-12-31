#!/bin/sh
# Setup script for new workspaces of this group project.
# soto runs it once in each new workspace, after the setup scripts of all
# members. It runs again with "soto create --setup", and when soto adds a member
# to a workspace that exists. Every step must therefore also work in a workspace
# that is already set up.
#
#   SOTO_WORKSPACE  the workspace directory, which is the current directory
#   SOTO_PROJECT    the id of the group project
#   SOTO_BRANCH     the branch
#
# The current directory has one worktree for each member. The examples use the
# members "api" and "web".
#
# Do not create files directly in the current directory, because "soto remove"
# refuses to delete them. soto links each file of the directory "files", next to
# this script, into every workspace. Create other files inside a member, at a
# path that Git ignores.
#
# "soto project teardown" edits the script that undoes what these steps leave
# outside the workspace, such as running containers.
set -e

# Start the containers that the members share. Without a name, Compose uses the
# name of the directory "api", which every workspace has.
# name=$(printf '%s' "$SOTO_PROJECT-$SOTO_BRANCH" | tr '[:upper:]' '[:lower:]' | tr -c 'a-z0-9_-' '-')
# docker compose --project-name "$name" --file api/compose.yaml up --detach

# Use the package in "api" as a dependency of "web".
# (cd web && npm install --no-save ../api)

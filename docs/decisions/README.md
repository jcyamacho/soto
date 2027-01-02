# Design decisions

Each design decision has one record, in the MADR 4.0.0 format.

## Rules for records

- Write the record before the documents and the code that follow from the
  decision. They can change without the decision changing.
- A record can describe code patterns or structure. It never links to or names
  the `README.md` of the repository, the other documents in `docs/`, or files of
  the code. Those can link to records.
- Add each new record to the list below.

## Records

1. [Model repositories and groups as one concept, the project](0001-model-repositories-and-groups-as-one-concept-the-project.md)
2. [Keep the configuration in a central directory with one directory per project](0002-keep-the-configuration-in-a-central-directory-with-one-directory-per-project.md)
3. [Register the repository automatically in `create`](0003-register-the-repository-automatically-in-create.md)
4. [Place all workspaces under one root](0004-place-all-workspaces-under-one-root.md)
5. [Derive all state from the layout and Git](0005-derive-all-state-from-the-layout-and-git.md)
6. [Link the shared files of a group project into its workspaces](0006-link-the-shared-files-of-a-group-project-into-its-workspaces.md)
7. [Resolve each member separately and let `create` run again](0007-resolve-each-member-separately-and-let-create-run-again.md)
8. [Check first, and do not undo a failed run](0008-check-first-and-do-not-undo-a-failed-run.md)
9. [Let `remove` decide about branches without a question](0009-let-remove-decide-about-branches-without-a-question.md)
10. [Run setup scripts only from the config directory](0010-run-setup-scripts-only-from-the-config-directory.md)
11. [Select the project with the `-p` option](0011-select-the-project-with-the-p-option.md)
12. [Change the directory with a shell function and a file](0012-change-the-directory-with-a-shell-function-and-a-file.md)
13. [Run any command in a workspace with `soto exec`](0013-run-any-command-in-a-workspace-with-soto-exec.md)
14. [Continue with the local state when the remote cannot be reached](0014-continue-with-the-local-state-when-the-remote-cannot-be-reached.md)
15. [Run a setup script again only on request](0015-run-a-setup-script-again-only-on-request.md)
16. [Undo a setup with a `teardown` script before the worktree is removed](0016-undo-a-setup-with-a-teardown-script-before-the-worktree-is-removed.md)
17. [Prepare a group workspace with scripts of the group project](0017-prepare-a-group-workspace-with-scripts-of-the-group-project.md)
18. [Open the config directory in the editor with `soto config`](0018-open-the-config-directory-in-the-editor-with-soto-config.md)
19. [Find merged workspaces from Git and remove them together](0019-find-merged-workspaces-from-git-and-remove-them-together.md)
20. [Name the workspace directory after the project and the branch](0020-name-the-workspace-directory-after-the-project-and-the-branch.md)
21. [Let `remove` delete the current workspace when the shell can leave it](0021-let-remove-delete-the-current-workspace-when-the-shell-can-leave-it.md)
22. [Publish the documentation as a website from this repository with VitePress](0022-publish-the-documentation-as-a-website-from-this-repository-with-vitepress.md)
23. [Add color and progress only on a terminal](0023-add-color-and-progress-only-on-a-terminal.md)
24. [Show each workspace in a picker built with Bubble Tea](0024-show-each-workspace-in-a-picker-built-with-bubble-tea.md)
25. [Treat every worktree of a registered repository as a workspace](0025-treat-every-worktree-of-a-registered-repository-as-a-workspace.md)
26. [Show merged workspaces, and remove them only by name](0026-show-merged-workspaces-and-remove-them-only-by-name.md)

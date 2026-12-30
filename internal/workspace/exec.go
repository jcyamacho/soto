package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/jcyamacho/soto/internal/config"
)

// Target finds the workspace that a command runs in: the workspace of branch,
// or, when branch is empty, the workspace of p that contains dir. Every
// member worktree must be on the branch of the workspace, and the error joins
// every failed check.
func Target(ctx context.Context, p config.Project, branch, dir string) (Workspace, error) {
	ws, err := locate(ctx, p, branch, dir)
	if err != nil {
		return Workspace{}, err
	}

	var errs []error
	for _, member := range ws.Members {
		errs = append(errs, checkOnBranch(ws, member))
	}

	if err := errors.Join(errs...); err != nil {
		return Workspace{}, err
	}

	return ws, nil
}

func locate(ctx context.Context, p config.Project, branch, dir string) (Workspace, error) {
	if branch != "" {
		return Find(ctx, p, branch)
	}

	workspaces, err := List(ctx, []config.Project{p})
	if err != nil {
		return Workspace{}, err
	}

	for _, ws := range workspaces {
		if contains(ws.Dir, dir) {
			return ws, nil
		}
	}

	return Workspace{}, fmt.Errorf("%w of project %q", ErrOutsideWorkspace, p.ID)
}

func checkOnBranch(ws Workspace, member Member) error {
	switch {
	case !member.Worktree:
		return &MissingWorktreeError{ProjectID: ws.Project.ID, Branch: ws.Branch, RepoID: member.Repo.ID, Dir: member.Dir}
	case member.dirMissing():
		return fmt.Errorf("%s: %w", member.Repo.ID, deletedDirError(member.Dir, member.Repo))
	case !member.on(ws.Branch):
		return fmt.Errorf("%s: the worktree at %s is on %s, not branch %q", member.Repo.ID, member.Dir, member.checkout(), ws.Branch)
	}

	return nil
}

// Exec runs a command in every member worktree, one after another in the
// order of the members, and reports one result for each. It continues after a
// failure.
func (w Workspace) Exec(ctx context.Context, runner Runner, command []string, report func(Result)) {
	for _, member := range w.Members {
		if err := runner.run(ctx, member.Dir, nil, command[0], command[1:]...); err != nil {
			report(failed(member.Repo.ID, err))

			continue
		}

		report(Result{RepoID: member.Repo.ID, Status: StatusOK})
	}
}

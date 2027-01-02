package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/jcyamacho/soto/internal/config"
)

// Target finds the workspace that a command runs in: the workspace of branch,
// or, when branch is empty, the workspace of p that contains dir. Every member
// worktree must be on the branch of the workspace. Otherwise the error joins a
// CheckError for each member that is not.
func (m Manager) Target(ctx context.Context, p config.Project, branch, dir string) (Workspace, error) {
	ws, err := m.locate(ctx, p, branch, dir)
	if err != nil {
		return Workspace{}, err
	}

	var errs []error
	for _, member := range ws.Members {
		if err := checkOnBranch(ws, member); err != nil {
			errs = append(errs, &CheckError{Subject: member.Repo.ID, Err: err})
		}
	}

	if err := errors.Join(errs...); err != nil {
		return Workspace{}, err
	}

	return ws, nil
}

func (m Manager) locate(ctx context.Context, p config.Project, branch, dir string) (Workspace, error) {
	if branch != "" {
		return m.Find(ctx, p, branch)
	}

	workspaces, err := m.List(ctx, []config.Project{p})
	if err != nil {
		return Workspace{}, err
	}

	var found *Workspace

	// A worktree can be inside another one, so the deepest directory wins.
	for _, ws := range workspaces {
		if contains(ws.Dir, dir) && (found == nil || contains(found.Dir, ws.Dir)) {
			found = &ws
		}
	}

	if found == nil {
		return Workspace{}, fmt.Errorf("%w of project %q", ErrOutsideWorkspace, p.ID)
	}

	return *found, nil
}

func checkOnBranch(ws Workspace, member Member) error {
	switch {
	case member.Worktree == WorktreeAbsent:
		return &MissingWorktreeError{ProjectID: ws.Project.ID, Branch: ws.Branch, Dir: member.Dir}
	case member.Worktree == WorktreeDeleted:
		return &DeletedDirError{Dir: member.Dir, RepoPath: member.Repo.Path}
	case !member.on(ws.Branch):
		return fmt.Errorf("the worktree at %s is on %s, not branch %q", member.Dir, checkoutText(member.Branch), ws.Branch)
	}

	return nil
}

// Exec runs a command in every member worktree, one after another in the order
// of the members. It calls report after each one, with the error of the command
// or nil. It continues after a failure and returns all failures.
func (w Workspace) Exec(ctx context.Context, runner Runner, command []string, report func(repoID string, err error)) error {
	var failures []error

	for _, member := range w.Members {
		err := runner.Run(ctx, member.Dir, nil, command[0], command[1:]...)
		report(member.Repo.ID, err)

		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", member.Repo.ID, err))
		}
	}

	return errors.Join(failures...)
}

package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// CreateReporter receives what CreatePlan.Execute did, as soon as it is done.
type CreateReporter interface {
	// Outdated reports that the result in one repository can be out of date,
	// because soto could not reach the remote.
	Outdated(repoID string, reason error)
	// Created reports the worktree of one repository.
	Created(result CreateResult)
	// LinkSkipped reports a file at link that is not the link to target, and
	// that soto left unchanged.
	LinkSkipped(link, target string)
	// LinksFailed reports that soto could not link the files of the group
	// project.
	LinksFailed(err error)
	// SetupFailed reports the setup script of one repository. The error is a
	// SetupError.
	SetupFailed(repoID string, err error)
}

// CreateResult is what create did to get the worktree of one repository.
type CreateResult struct {
	RepoID string
	Action CreateAction
	Branch string
	// From is the base of a new branch, or the branch on the remote that the
	// branch tracks. It is empty for the other actions.
	From string
	// Err is the reason why the worktree could not be added, or nil.
	Err error
}

// Execute creates the worktrees, links the files of a group project, and runs
// the setup scripts. It continues after a failure and does not undo what it
// created: running create again completes the workspace, but repeats a failed
// setup script only with SetupAllWorktrees. The error joins every failure that
// it reported.
func (p *CreatePlan) Execute(ctx context.Context, runner Runner, reporter CreateReporter) error {
	for _, member := range p.members {
		if member.outdated != nil {
			reporter.Outdated(member.source.ID, member.outdated)
		}
	}

	var failures []error
	var toSetUp []memberPlan

	for _, member := range p.members {
		err := p.addWorktree(ctx, member)

		reporter.Created(CreateResult{
			RepoID: member.source.ID,
			Action: member.action,
			Branch: p.branch,
			From:   member.from,
			Err:    err,
		})

		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", member.source.ID, err))

			continue
		}

		if p.setup.includes(member.action) {
			toSetUp = append(toSetUp, member)
		}
	}

	if p.project.Group {
		filesDir := p.project.FilesDir()

		skipped, err := linkFiles(filesDir, p.Dir)
		for _, name := range skipped {
			reporter.LinkSkipped(filepath.Join(p.Dir, name), filepath.Join(filesDir, name))
		}

		if err != nil {
			reporter.LinksFailed(err)

			failures = append(failures, err)
		}
	}

	for _, member := range toSetUp {
		if err := p.runSetup(ctx, runner, member); err != nil {
			err = &SetupError{ProjectID: p.project.ID, Branch: p.branch, Err: err}
			reporter.SetupFailed(member.source.ID, err)

			failures = append(failures, fmt.Errorf("%s: %w", member.source.ID, err))
		}
	}

	return errors.Join(failures...)
}

func (p *CreatePlan) addWorktree(ctx context.Context, member memberPlan) error {
	if err := os.MkdirAll(filepath.Dir(member.dir), 0o755); err != nil {
		return err
	}

	repo := member.source.repo

	switch member.action {
	case KeepWorktree:
		return nil
	case ReuseBranch:
		return repo.AddWorktree(ctx, member.dir, p.branch)
	case TrackBranch:
		return repo.AddTrackingWorktree(ctx, member.dir, p.branch, member.remote)
	case CreateBranch:
		// The branch starts at the commit that the check step resolved, also
		// when the base moved since then.
		return repo.AddNewBranchWorktree(ctx, member.dir, p.branch, member.start)
	default:
		return fmt.Errorf("unknown action %d", member.action)
	}
}

package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// CreateReporter receives what CreatePlan.Execute does, as soon as it is known.
type CreateReporter interface {
	// Creating reports that soto starts to add the worktree of one repository,
	// which can take long in a large one. Execute calls done when that ended,
	// before it reports anything else.
	Creating(repoID string) (done func())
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
	// SetupFailed reports the setup script of one repository or of the group
	// project. The error is a SetupError.
	SetupFailed(projectID string, err error)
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

	toSetUp, worktreesErr := p.addWorktrees(ctx, reporter)
	linksErr := p.linkGroupFiles(reporter)
	membersErr := p.setUpMembers(ctx, runner, reporter, toSetUp)

	var groupErr error

	// The setup of the group project uses every member, so each one must be
	// ready. The script is due when the setup of a member is.
	if p.project.Group && len(toSetUp) > 0 && worktreesErr == nil && membersErr == nil {
		groupErr = p.setUpGroup(ctx, runner, reporter)
	}

	return errors.Join(worktreesErr, linksErr, membersErr, groupErr)
}

// addWorktrees gets the worktree of every member. It returns the members whose
// setup script must run, and an error that joins every failure.
func (p *CreatePlan) addWorktrees(ctx context.Context, reporter CreateReporter) ([]memberPlan, error) {
	var toSetUp []memberPlan
	var failures []error

	for _, member := range p.members {
		done := reporter.Creating(member.source.ID)
		err := p.addWorktree(ctx, member)

		done()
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

	return toSetUp, errors.Join(failures...)
}

// linkGroupFiles links the files of a group project into the workspace
// directory. It does nothing for a repository project.
func (p *CreatePlan) linkGroupFiles(reporter CreateReporter) error {
	if !p.project.Group {
		return nil
	}

	filesDir := p.project.FilesDir()

	skipped, err := linkFiles(filesDir, p.Dir)
	for _, name := range skipped {
		reporter.LinkSkipped(filepath.Join(p.Dir, name), filepath.Join(filesDir, name))
	}

	if err != nil {
		reporter.LinksFailed(err)
	}

	return err
}

// setUpMembers runs the setup script of each member. It continues after a
// failure, and the error joins every failure.
func (p *CreatePlan) setUpMembers(ctx context.Context, runner Runner, reporter CreateReporter, members []memberPlan) error {
	var failures []error

	for _, member := range members {
		if err := p.runSetup(ctx, runner, member); err != nil {
			failures = append(failures, p.setupFailed(reporter, member.source.ID, err))
		}
	}

	return errors.Join(failures...)
}

func (p *CreatePlan) setUpGroup(ctx context.Context, runner Runner, reporter CreateReporter) error {
	if err := p.runGroupSetup(ctx, runner); err != nil {
		return p.setupFailed(reporter, p.project.ID, err)
	}

	return nil
}

// setupFailed reports the failed setup script of a project and returns the
// error for the result of Execute.
func (p *CreatePlan) setupFailed(reporter CreateReporter, projectID string, err error) error {
	err = &SetupError{ProjectID: p.project.ID, Branch: p.branch, Err: err}
	reporter.SetupFailed(projectID, err)

	return fmt.Errorf("%s: %w", projectID, err)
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

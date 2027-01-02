package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"syscall"
)

// RemoveReporter receives what RemovePlan.Execute does, as soon as it is known.
type RemoveReporter interface {
	// Removing reports that soto starts to remove the worktree of one
	// repository, which can take long in a large one. Execute calls done when
	// that ended, before it reports anything else.
	Removing(repoID string) (done func())
	// Outdated reports that soto may not know every merged branch of one
	// repository, because it could not reach the remote.
	Outdated(repoID string, reason error)
	// Removed reports the worktree of one repository.
	Removed(result RemoveResult)
	// TeardownFailed reports the teardown script of one repository, whose
	// worktree stays, or of the group project, whose workspace stays. The error
	// is a TeardownError.
	TeardownFailed(projectID string, err error)
	// DirFailed reports that soto could not remove the directory of a group
	// workspace.
	DirFailed(err error)
}

// RemoveResult is what remove did with the worktree of one repository.
type RemoveResult struct {
	RepoID string
	// Branch is the branch that was checked out in the worktree. It is empty
	// when HEAD was detached.
	Branch string
	// Outcome is what remove did with the branch of the workspace.
	Outcome BranchOutcome
	// Err is the reason of a failure, or nil.
	Err error
}

// Execute runs the teardown scripts, removes the worktrees, the links, and the
// workspace directories, and deletes branches according to the branch policy. It
// continues after a failure, and running remove again completes the removal. The
// error joins every failure that it reported.
func (p *RemovePlan) Execute(ctx context.Context, runner Runner, reporter RemoveReporter) error {
	for _, repo := range p.outdated {
		reporter.Outdated(repo.id, repo.reason)
	}

	var failures []error

	for _, item := range p.removals {
		failures = append(failures, p.removeWorkspace(ctx, runner, item, reporter))
	}

	// Rmdir deletes only an empty directory, so this removes the directory of the
	// project when its last workspace is gone. Unlike os.Remove, it keeps a
	// symbolic link, which can lead to a directory with other workspaces.
	_ = syscall.Rmdir(p.project.WorkspacesDir())

	return errors.Join(failures...)
}

func (p *RemovePlan) removeWorkspace(ctx context.Context, runner Runner, item removal, reporter RemoveReporter) error {
	// The setup of the group project ran last, so its teardown runs first. What
	// it did not stop can still use the members, so they all stay.
	if err := p.runGroupTeardown(ctx, runner, item.ws); err != nil {
		return teardownFailed(reporter, p.project.ID, err)
	}

	var failures []error

	keep := map[string]bool{}

	// Create runs the setup scripts in the order of the members when every
	// worktree exists. The teardown scripts undo them in the opposite order,
	// before soto removes the first worktree.
	for _, member := range slices.Backward(item.ws.Members) {
		if err := p.runTeardown(ctx, runner, item.ws, member); err != nil {
			failures = append(failures, teardownFailed(reporter, member.Repo.ID, err))
			keep[member.Repo.ID] = true
		}
	}

	for _, member := range item.ws.Members {
		if member.Worktree == WorktreeAbsent || keep[member.Repo.ID] {
			continue
		}

		done := reporter.Removing(member.Repo.ID)
		outcome, err := p.removeMember(ctx, item.ws.Branch, member)

		done()
		reporter.Removed(RemoveResult{RepoID: member.Repo.ID, Branch: member.Branch, Outcome: outcome, Err: err})

		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", member.Repo.ID, err))
		}
	}

	// A failed member keeps its worktree, so the directory stays for the next
	// run.
	if len(failures) > 0 || !p.project.Group {
		return errors.Join(failures...)
	}

	if err := p.removeDir(item); err != nil {
		reporter.DirFailed(err)

		return err
	}

	return nil
}

// teardownFailed reports the failed teardown script of a project and returns the
// error for the result of Execute.
func teardownFailed(reporter RemoveReporter, projectID string, err error) error {
	err = &TeardownError{Err: err}
	reporter.TeardownFailed(projectID, err)

	return fmt.Errorf("%s: %w", projectID, err)
}

// runGroupTeardown runs the teardown script of a group project in the workspace
// directory. It does nothing for a repository project or without a script.
func (p *RemovePlan) runGroupTeardown(ctx context.Context, runner Runner, ws Workspace) error {
	if p.opts.SkipTeardown || !p.project.Group {
		return nil
	}

	script := groupScript{
		file:      p.project.TeardownScript(),
		project:   p.project,
		branch:    ws.Branch,
		workspace: ws.Dir,
	}

	return script.run(ctx, runner)
}

// runTeardown runs the teardown script of one repository in its worktree. It does
// nothing without a script, or without the directory in which the script runs.
func (p *RemovePlan) runTeardown(ctx context.Context, runner Runner, ws Workspace, member Member) error {
	if p.opts.SkipTeardown || member.Worktree != WorktreePresent {
		return nil
	}

	script := worktreeScript{
		file:      member.Repo.TeardownScript(),
		repo:      member.Repo,
		branch:    ws.Branch,
		worktree:  member.Dir,
		workspace: ws.Dir,
	}

	return script.run(ctx, runner)
}

// removeMember removes one worktree and decides about the branch of the
// workspace.
func (p *RemovePlan) removeMember(ctx context.Context, branch string, member Member) (BranchOutcome, error) {
	s := p.manager.source(member.Repo)

	if err := s.repo.RemoveWorktree(ctx, member.Dir, p.opts.Force); err != nil {
		return 0, err
	}

	// A worktree that the user moved to another branch does not decide about
	// the branch of the workspace or about its own branch.
	if !member.on(branch) {
		return BranchNotConsidered, nil
	}

	outcome, err := s.applyPolicy(ctx, branch, p.opts.Branches)
	if err != nil {
		return 0, fmt.Errorf("removed the worktree, but not the branch %q: %w", branch, err)
	}

	return outcome, nil
}

func (p *RemovePlan) removeDir(item removal) error {
	if p.opts.Force {
		return os.RemoveAll(item.ws.Dir)
	}

	for _, link := range item.links {
		if err := os.Remove(link); err != nil {
			return err
		}
	}

	return os.Remove(item.ws.Dir)
}

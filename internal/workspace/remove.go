package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

// BranchPolicy says what remove does with the local branch of a removed
// worktree.
type BranchPolicy int

const (
	// DeleteMergedBranches deletes a branch only when no change would be lost.
	DeleteMergedBranches BranchPolicy = iota
	// KeepBranches keeps every branch.
	KeepBranches
	// DeleteBranches deletes a branch also when changes would be lost.
	DeleteBranches
)

// RemoveOptions are the options of `soto remove`.
type RemoveOptions struct {
	// Force discards changes, untracked files, and files that soto did not
	// create.
	Force    bool
	Branches BranchPolicy
	// SkipTeardown removes the worktrees without running the teardown scripts.
	SkipTeardown bool
	// CanLeave allows the removal of the workspace that contains the current
	// directory. The caller must then change to RemovePlan.ExitDir when the
	// current directory is gone.
	CanLeave bool
}

// RemovePlan is the result of a check step that found no problem.
type RemovePlan struct {
	manager  Manager
	project  config.Project
	opts     RemoveOptions
	removals []removal
	// outdated are the repositories whose merged branches soto may not know.
	outdated []outdatedRepo
}

// Empty reports whether the plan removes no workspace.
func (p *RemovePlan) Empty() bool { return len(p.removals) == 0 }

// ExitDir returns a directory that the plan does not remove, for a caller whose
// current directory is inside a workspace of the plan. It is empty when the
// current directory is outside all of them.
func (p *RemovePlan) ExitDir() string {
	for _, item := range p.removals {
		if item.exitDir != "" {
			return item.exitDir
		}
	}

	return ""
}

type removal struct {
	ws Workspace
	// exitDir is where to go from the current directory. It is empty when the
	// current directory is outside the workspace.
	exitDir string
	// links are the links that soto created in the directory of a group
	// workspace.
	links []string
}

// PlanRemove runs the check step of remove for the workspace of every branch.
// cwd is the current directory. Without RemoveOptions.CanLeave, it must not be
// inside a workspace that remove deletes. PlanRemove changes nothing. The error
// joins a NotFoundError for each branch without a workspace and a CheckError for
// each workspace with a failed check.
func (m Manager) PlanRemove(ctx context.Context, p config.Project, branches []string, cwd string, opts RemoveOptions) (*RemovePlan, error) {
	plan := &RemovePlan{manager: m, project: p, opts: opts}

	var errs []error

	for _, branch := range uniqueBranches(branches) {
		ws, err := m.Find(ctx, p, branch)
		if missing, ok := errors.AsType[*NotFoundError](err); ok {
			errs = append(errs, missing)

			continue
		}
		if err != nil {
			errs = append(errs, &CheckError{Subject: branch, Err: err})

			continue
		}

		item, err := m.checkRemoval(ctx, ws, cwd, opts)
		if err != nil {
			errs = append(errs, &CheckError{Subject: branch, Err: err})

			continue
		}

		plan.removals = append(plan.removals, item)
	}

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	return plan, nil
}

// PlanRemoveMerged runs the check step of remove for every merged workspace of
// the project, after it fetched the base branches. Like PlanRemove, it removes
// nothing. The error joins a CheckError for each repository that soto cannot
// fetch, or for each workspace with a failed check or of which soto cannot tell
// whether it is merged.
func (m Manager) PlanRemoveMerged(ctx context.Context, p config.Project, cwd string, opts RemoveOptions) (*RemovePlan, error) {
	workspaces, err := m.List(ctx, []config.Project{p})
	if err != nil {
		return nil, err
	}

	plan := &RemovePlan{manager: m, project: p, opts: opts}
	if len(workspaces) == 0 {
		return plan, nil
	}

	plan.outdated, err = m.fetchBases(ctx, p.Repos)
	if err != nil {
		return nil, err
	}

	var errs []error

	for _, status := range m.Statuses(ctx, workspaces) {
		ws := status.Workspace

		if status.Err != nil {
			errs = append(errs, &CheckError{Subject: ws.Branch, Err: status.Err})

			continue
		}

		if status.State != StateMerged {
			continue
		}

		item, err := m.checkRemoval(ctx, ws, cwd, opts)
		if err != nil {
			errs = append(errs, &CheckError{Subject: ws.Branch, Err: err})

			continue
		}

		plan.removals = append(plan.removals, item)
	}

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	return plan, nil
}

func uniqueBranches(branches []string) []string {
	var unique []string
	for _, branch := range branches {
		if !slices.Contains(unique, branch) {
			unique = append(unique, branch)
		}
	}

	return unique
}

// checkRemoval runs the checks of one workspace. The error joins every failed
// check.
func (m Manager) checkRemoval(ctx context.Context, ws Workspace, cwd string, opts RemoveOptions) (removal, error) {
	var errs []error

	exit := exitDir(ws, cwd)
	if exit != "" && !opts.CanLeave {
		errs = append(errs, &CurrentDirError{ProjectID: ws.Project.ID, Dir: ws.Dir, ExitDir: exit})
	}

	for _, member := range ws.Members {
		// With force, soto removes a worktree whatever it contains, also when Git
		// cannot read it.
		if opts.Force || member.Worktree == WorktreeAbsent {
			continue
		}

		content, err := m.inspectWorktree(ctx, member)
		if err != nil {
			errs = append(errs, err)

			continue
		}

		errs = append(errs, content.check(member, ws.Branch))
	}

	var links []string

	if ws.Project.Group {
		content, err := inspectGroupDir(ws)
		if err != nil {
			errs = append(errs, err)
		}

		if len(content.foreign) > 0 && !opts.Force {
			errs = append(errs, &ForceError{Reason: ForceForeignFiles, Dir: ws.Dir, Files: content.foreign})
		}

		links = content.links
	}

	if err := errors.Join(errs...); err != nil {
		return removal{}, err
	}

	return removal{ws: ws, exitDir: exit, links: links}, nil
}

// exitDir returns the directory to change to from cwd before ws is gone: the
// source repository of the worktree that contains cwd, or else the workspace
// root. It is empty when cwd is outside ws.
func exitDir(ws Workspace, cwd string) string {
	if !contains(ws.Dir, cwd) {
		return ""
	}

	for _, member := range ws.Members {
		if member.Worktree != WorktreeAbsent && contains(member.Dir, cwd) {
			return member.Repo.Path
		}
	}

	return ws.Project.WorkspaceRoot
}

// worktreeContent is what would be lost with the worktree of a member. It is
// empty when the directory of the worktree was deleted.
type worktreeContent struct {
	dirty      bool
	submodules bool
	// unreadable is the reason why Git cannot read the worktree, or nil. The
	// other fields are then unknown.
	unreadable error
}

func (m Manager) inspectWorktree(ctx context.Context, member Member) (worktreeContent, error) {
	if member.Worktree == WorktreeDeleted {
		return worktreeContent{}, nil
	}

	content, err := readWorktree(ctx, m.repo(member.Dir))

	// An interruption says nothing about the worktree.
	if err != nil && ctx.Err() == nil {
		return worktreeContent{unreadable: err}, nil
	}

	return content, err
}

func readWorktree(ctx context.Context, worktree git.Repo) (worktreeContent, error) {
	dirty, err := worktree.IsDirty(ctx)
	if err != nil {
		return worktreeContent{}, err
	}

	submodules, err := worktree.HasSubmodules(ctx)
	if err != nil {
		return worktreeContent{}, err
	}

	return worktreeContent{dirty: dirty, submodules: submodules}, nil
}

// check returns an error that joins a ForceError for every reason why remove
// needs RemoveOptions.Force for the worktree of member. branch is the branch of
// the workspace.
func (c worktreeContent) check(member Member, branch string) error {
	var errs []error

	if !member.on(branch) {
		errs = append(errs, &ForceError{Reason: ForceOtherBranch, Dir: member.Dir, Branch: member.Branch})
	}

	// Without the directory, soto cannot check for submodules, and Git would
	// delete their repositories.
	if member.Worktree == WorktreeDeleted {
		errs = append(errs, &ForceError{Reason: ForceDeletedDir, Dir: member.Dir})
	}

	if c.unreadable != nil {
		errs = append(errs, &ForceError{Reason: ForceUnreadable, Dir: member.Dir, Err: c.unreadable})
	}

	if c.dirty {
		errs = append(errs, &ForceError{Reason: ForceDirty, Dir: member.Dir})
	}

	if c.submodules {
		errs = append(errs, &ForceError{Reason: ForceSubmodules, Dir: member.Dir})
	}

	return errors.Join(errs...)
}

// groupDirContent is what the directory of a group workspace contains besides
// the worktrees of the members.
type groupDirContent struct {
	// links are the links that soto created.
	links []string
	// foreign are the names of the other entries.
	foreign []string
}

func inspectGroupDir(ws Workspace) (groupDirContent, error) {
	entries, err := os.ReadDir(ws.Dir)
	if err != nil {
		return groupDirContent{}, err
	}

	var content groupDirContent

	for _, entry := range entries {
		path := filepath.Join(ws.Dir, entry.Name())

		if slices.ContainsFunc(ws.Members, func(m Member) bool { return m.Worktree != WorktreeAbsent && m.Dir == path }) {
			continue
		}

		if isProjectLink(ws.Project.FilesDir(), path) {
			content.links = append(content.links, path)
		} else {
			content.foreign = append(content.foreign, entry.Name())
		}
	}

	return content, nil
}

// RemoveReporter receives what RemovePlan.Execute did, as soon as it is done.
type RemoveReporter interface {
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

	// os.Remove deletes only an empty directory, so this removes the
	// directory of the project when its last workspace is gone.
	_ = os.Remove(p.project.WorkspacesDir())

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

		outcome, err := p.removeMember(ctx, item.ws.Branch, member)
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

// BranchOutcome says what remove did with the local branch of a worktree.
type BranchOutcome int

const (
	// BranchDeleted is the outcome of a branch whose deletion loses no change,
	// or that the user wants to delete.
	BranchDeleted BranchOutcome = iota + 1
	// BranchKept is the outcome of a branch that the user wants to keep.
	BranchKept
	// BranchUnmerged is the outcome of a branch with changes that exist nowhere
	// else.
	BranchUnmerged
	// BranchIsBase is the outcome of a branch with the name of the base branch.
	BranchIsBase
	// BranchBaseUnknown is the outcome of a branch that could be the base
	// branch.
	BranchBaseUnknown
	// BranchNotConsidered is the outcome when the worktree was on another branch
	// than the workspace. soto keeps both branches.
	BranchNotConsidered
)

// branchFacts are what decides about the local branch of a removed worktree.
type branchFacts struct {
	// base is the base branch according to what Git has locally. It has no name
	// in a repository that uses no remote and has a detached HEAD.
	base baseBranch
	// baseUnknown is true when the repository uses a remote and nothing names
	// its default branch. Any branch can then be the base branch.
	baseUnknown bool
	// merged is true when deleting the branch loses no change. It is read only
	// for the policy DeleteMergedBranches.
	merged bool
}

// decideBranch returns what remove must do with a local branch. soto never
// deletes the base branch, or a branch that could be the base branch.
func decideBranch(branch string, policy BranchPolicy, facts branchFacts) BranchOutcome {
	switch {
	case branch == facts.base.name:
		return BranchIsBase
	case policy == KeepBranches:
		return BranchKept
	case facts.baseUnknown:
		return BranchBaseUnknown
	case policy == DeleteBranches || facts.merged:
		return BranchDeleted
	}

	return BranchUnmerged
}

// applyPolicy decides about a local branch, and deletes it when that is the
// decision.
func (s source) applyPolicy(ctx context.Context, branch string, policy BranchPolicy) (BranchOutcome, error) {
	facts, err := s.branchFacts(ctx, branch, policy)
	if err != nil {
		return 0, err
	}

	outcome := decideBranch(branch, policy, facts)
	if outcome != BranchDeleted {
		return outcome, nil
	}

	if err := s.repo.DeleteBranch(ctx, branch); err != nil {
		return 0, err
	}

	return outcome, nil
}

func (s source) branchFacts(ctx context.Context, branch string, policy BranchPolicy) (branchFacts, error) {
	base, err := s.recordedBase(ctx)
	if err != nil {
		return branchFacts{}, err
	}

	facts := branchFacts{base: base.baseBranch, baseUnknown: base.unknown}
	if policy != DeleteMergedBranches || facts.baseUnknown {
		return facts, nil
	}

	facts.merged, err = s.branchIsMerged(ctx, base, branch)
	if err != nil {
		return branchFacts{}, err
	}

	return facts, nil
}

// branchIsMerged reports whether deleting the local branch loses no change:
// its tip is reachable from its upstream, or the base has all of its work.
func (s source) branchIsMerged(ctx context.Context, base recordedBase, branch string) (bool, error) {
	upstream, err := s.repo.Upstream(ctx, branch)
	if err != nil {
		return false, err
	}

	if upstream != "" {
		pushed, err := s.repo.IsAncestor(ctx, git.LocalRef(branch), upstream)
		if err != nil || pushed {
			return pushed, err
		}
	}

	work, err := s.compareWithBase(ctx, base, branch)

	return err == nil && work != workUnmerged, err
}

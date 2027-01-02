package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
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
			errs = append(errs, err)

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
			errs = append(errs, err)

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

// checkRemoval runs the checks of one workspace. The error is a CheckError that
// joins every failed check.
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
		return removal{}, &CheckError{Subject: ws.Branch, Err: err}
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

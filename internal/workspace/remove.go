package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

// BranchPolicy says what remove does with the local branch of a removed
// worktree.
type BranchPolicy int

const (
	// BranchesIfMerged deletes a branch only when no change would be lost.
	BranchesIfMerged BranchPolicy = iota
	BranchesKeep
	BranchesDelete
)

// RemoveOptions are the options of `soto remove`.
type RemoveOptions struct {
	// Force discards changes, untracked files, and files that soto did not
	// create.
	Force    bool
	Branches BranchPolicy
}

// RemovePlan is the result of a check step that found no problem.
type RemovePlan struct {
	project config.Project
	opts    RemoveOptions
	items   []removal
}

type removal struct {
	ws Workspace
	// links are the links that soto created in the directory of a group
	// workspace.
	links []string
}

// PlanRemove runs the check step of remove for the workspace of every branch.
// cwd is the current directory, which must not be inside a workspace that
// remove deletes. PlanRemove changes nothing. The error joins every failed
// check.
func PlanRemove(ctx context.Context, p config.Project, branches []string, cwd string, opts RemoveOptions) (*RemovePlan, error) {
	plan := &RemovePlan{project: p, opts: opts}

	var errs []error

	for _, branch := range uniqueBranches(branches) {
		ws, err := Find(ctx, p, branch)
		if _, missing := errors.AsType[*NotFoundError](err); missing {
			errs = append(errs, err)

			continue
		}
		if err != nil {
			return nil, err
		}

		item, err := checkRemoval(ctx, ws, cwd, opts.Force)
		errs = append(errs, err)
		plan.items = append(plan.items, item)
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
// check, and each one names the branch.
func checkRemoval(ctx context.Context, ws Workspace, cwd string, force bool) (removal, error) {
	item := removal{ws: ws}

	var errs []error

	if contains(ws.Dir, cwd) {
		errs = append(errs, fmt.Errorf("the current directory is inside the workspace %s", ws.Dir))
	}

	for _, member := range ws.Members {
		if member.Worktree {
			errs = append(errs, checkWorktreeRemoval(ctx, ws, member)...)
		}
	}

	if ws.Project.Group {
		links, err := checkDirRemoval(ws)
		item.links = links
		errs = append(errs, err)
	}

	if force {
		errs = slices.DeleteFunc(errs, func(err error) bool {
			_, skipped := errors.AsType[*ForceError](err)

			return skipped
		})
	}

	return item, joinChecks(ws.Branch, errs...)
}

// checkWorktreeRemoval returns every reason to keep one worktree.
func checkWorktreeRemoval(ctx context.Context, ws Workspace, member Member) []error {
	var errs []error

	if !member.on(ws.Branch) {
		errs = append(errs, &ForceError{Reason: fmt.Sprintf("the worktree %s is on %s", member.Dir, member.checkout())})
	}

	// Without the directory, soto cannot check for submodules, and Git would
	// delete their repositories.
	if member.dirMissing() {
		return append(errs, &ForceError{Reason: fmt.Sprintf("the worktree %s is registered in Git but its directory is missing", member.Dir)})
	}

	worktree := git.Repo{Dir: member.Dir}

	dirty, err := worktree.IsDirty(ctx)
	if err != nil {
		return append(errs, err)
	}

	if dirty {
		errs = append(errs, &ForceError{
			Reason:   fmt.Sprintf("the worktree %s has uncommitted changes or untracked files", member.Dir),
			Discards: true,
		})
	}

	hasSubmodules, err := worktree.HasSubmodules(ctx)
	if err != nil {
		return append(errs, err)
	}

	if hasSubmodules {
		errs = append(errs, &ForceError{Reason: fmt.Sprintf("the worktree %s contains initialized submodules, whose unpushed commits would be lost", member.Dir)})
	}

	return errs
}

// checkDirRemoval returns the links that soto created in the directory of a
// group workspace. It fails when the directory contains other files.
func checkDirRemoval(ws Workspace) (links []string, err error) {
	entries, err := os.ReadDir(ws.Dir)
	if err != nil {
		return nil, err
	}

	var foreign []string

	for _, entry := range entries {
		path := filepath.Join(ws.Dir, entry.Name())

		switch {
		case slices.ContainsFunc(ws.Members, func(m Member) bool { return m.Worktree && m.Dir == path }):
		case isProjectLink(ws.Project.FilesDir(), path):
			links = append(links, path)
		default:
			foreign = append(foreign, entry.Name())
		}
	}

	if len(foreign) > 0 {
		return links, &ForceError{
			Reason:   fmt.Sprintf("%s contains files that soto did not create (%s)", ws.Dir, strings.Join(foreign, ", ")),
			Discards: true,
		}
	}

	return links, nil
}

// Execute removes the worktrees, the links, and the workspace directories,
// and deletes branches according to the branch policy. It continues after a
// failure, and running remove again completes the removal.
func (p *RemovePlan) Execute(ctx context.Context, report func(Result)) {
	for _, item := range p.items {
		p.removeWorkspace(ctx, item, report)
	}

	// os.Remove deletes only an empty directory, so this removes the
	// directory of the project when its last workspace is gone.
	_ = os.Remove(p.project.WorkspacesDir())
}

func (p *RemovePlan) removeWorkspace(ctx context.Context, item removal, report func(Result)) {
	complete := true

	for _, member := range item.ws.Members {
		if !member.Worktree {
			continue
		}

		result := p.removeMember(ctx, item.ws, member)
		report(result)

		complete = complete && !result.Failed()
	}

	// A failed member keeps its worktree, so the directory stays for the next
	// run.
	if !complete || !p.project.Group {
		return
	}

	if err := p.removeDir(item); err != nil {
		report(failed("", err))
	}
}

func (p *RemovePlan) removeMember(ctx context.Context, ws Workspace, member Member) Result {
	s := newSource(member.Repo)

	if err := s.git.RemoveWorktree(ctx, member.Dir, p.opts.Force); err != nil {
		return failed(s.ID, err)
	}

	result := Result{RepoID: s.ID, Status: StatusRemoved, Branch: member.Branch}

	// A worktree that the user moved to another branch does not decide about
	// the branch of the workspace or about its own branch.
	if !member.on(ws.Branch) {
		result.Outcome = BranchNotConsidered

		return result
	}

	outcome, err := s.decideBranch(ctx, ws.Branch, p.opts.Branches)
	if err == nil && outcome == BranchDeleted {
		err = s.git.DeleteBranch(ctx, ws.Branch)
	}

	if err != nil {
		return failed(s.ID, fmt.Errorf("removed the worktree, but not the branch %q: %w", ws.Branch, err))
	}

	result.Outcome = outcome

	return result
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

// decideBranch returns what remove must do with a local branch.
func (s source) decideBranch(ctx context.Context, branch string, policy BranchPolicy) (BranchOutcome, error) {
	base, known, err := s.recordedBase(ctx)
	if err != nil {
		return 0, err
	}

	switch {
	case branch == base.name:
		return BranchIsBase, nil
	case policy == BranchesKeep:
		return BranchKept, nil
	case !known:
		return BranchBaseUnknown, nil
	case policy == BranchesDelete:
		return BranchDeleted, nil
	}

	merged, err := s.branchIsMerged(ctx, base, branch)
	if err != nil {
		return 0, err
	}

	if !merged {
		return BranchUnmerged, nil
	}

	return BranchDeleted, nil
}

// recordedBase returns the base branch according to what Git has locally. The
// base branch is unknown when the repository uses a remote and nothing names
// its default branch: any branch can then be the base branch. A repository that
// uses no remote and has a detached HEAD is known to have no base branch.
func (s source) recordedBase(ctx context.Context) (base baseBranch, known bool, err error) {
	name, err := s.remoteName(ctx)
	if errors.Is(err, errAmbiguousRemote) {
		return baseBranch{}, false, nil
	}
	if err != nil {
		return baseBranch{}, false, err
	}

	remote, err := s.recordedRemote(ctx, name)
	if err != nil {
		return baseBranch{}, false, err
	}

	base, err = s.baseBranch(ctx, remote)

	return base, base.name != "" || !remote.inUse(), err
}

// branchIsMerged reports whether deleting the local branch loses no change:
// its tip is reachable from the base or from its upstream, or merging it into
// the base would add nothing.
func (s source) branchIsMerged(ctx context.Context, base baseBranch, branch string) (bool, error) {
	tip := git.LocalRef(branch)

	upstream, hasUpstream, err := s.git.Upstream(ctx, branch)
	if err != nil {
		return false, err
	}

	if hasUpstream {
		pushed, err := s.git.IsAncestor(ctx, tip, upstream)
		if err != nil || pushed {
			return pushed, err
		}
	}

	if base.name == "" {
		return false, nil
	}

	baseExists, err := s.git.RefExists(ctx, base.ref())
	if err != nil || !baseExists {
		return false, err
	}

	merged, err := s.git.IsAncestor(ctx, tip, base.ref())
	if err != nil || merged {
		return merged, err
	}

	return s.git.MergeAddsNothing(ctx, base.ref(), tip)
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

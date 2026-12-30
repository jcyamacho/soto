package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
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
// It changes nothing. It returns every failed check.
func PlanRemove(ctx context.Context, projects config.Projects, p config.Project, branches []string, cwd string, opts RemoveOptions) (*RemovePlan, []error) {
	plan := &RemovePlan{project: p, opts: opts}

	var errs []error

	for _, branch := range uniqueBranches(branches) {
		ws, found, err := Find(ctx, projects, p, branch)
		if err != nil {
			return nil, []error{err}
		}

		if !found {
			errs = append(errs, fmt.Errorf("the workspace %q of project %q does not exist", branch, p.ID))

			continue
		}

		item, itemErrs := checkRemoval(ctx, ws, cwd, opts.Force)
		for _, err := range itemErrs {
			errs = append(errs, fmt.Errorf("%s: %w", branch, err))
		}

		plan.items = append(plan.items, item)
	}

	if len(errs) > 0 {
		return nil, errs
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

func checkRemoval(ctx context.Context, ws Workspace, cwd string, force bool) (removal, []error) {
	item := removal{ws: ws}

	var errs []error

	if contains(ws.Dir, cwd) {
		errs = append(errs, fmt.Errorf("the current directory is inside the workspace %s", ws.Dir))
	}

	for _, member := range ws.Members {
		if !member.Worktree {
			continue
		}

		if !member.on(ws.Branch) && !force {
			errs = append(errs, fmt.Errorf("the worktree %s is on %s; pass --force to remove it", member.Dir, checkout(member)))
		}

		dirty, err := git.Repo{Dir: member.Dir}.IsDirty(ctx)
		if err != nil {
			errs = append(errs, err)

			continue
		}

		if dirty && !force {
			errs = append(errs, fmt.Errorf("the worktree %s has uncommitted changes or untracked files; pass --force to discard them", member.Dir))
		}

		hasSubmodules, err := git.Repo{Dir: member.Dir}.HasSubmodules(ctx)
		if err != nil {
			errs = append(errs, err)
		}

		if hasSubmodules && !force {
			errs = append(errs, fmt.Errorf("the worktree %s contains initialized submodules, whose unpushed commits would be lost; pass --force to remove it", member.Dir))
		}
	}

	if !ws.Project.IsGroup() {
		return item, errs
	}

	entries, err := os.ReadDir(ws.Dir)
	if err != nil {
		return item, append(errs, err)
	}

	var foreign []string

	for _, entry := range entries {
		path := filepath.Join(ws.Dir, entry.Name())

		switch {
		case slices.ContainsFunc(ws.Members, func(m Member) bool { return m.Worktree && m.Dir == path }):
		case isProjectLink(ws.Project.FilesDir(), path):
			item.links = append(item.links, path)
		default:
			foreign = append(foreign, entry.Name())
		}
	}

	if len(foreign) > 0 && !force {
		errs = append(errs, fmt.Errorf("%s contains files that soto did not create (%s); pass --force to discard them", ws.Dir, strings.Join(foreign, ", ")))
	}

	return item, errs
}

func checkout(member Member) string {
	if member.Branch == "" {
		return "a detached HEAD"
	}

	return fmt.Sprintf("branch %q", member.Branch)
}

// Execute removes the worktrees, the links, and the workspace directories,
// and deletes branches according to the branch policy. It writes the report
// to stderr and reports whether every repository succeeded. Running remove
// again completes a removal that failed for one repository.
func (p *RemovePlan) Execute(ctx context.Context, stderr io.Writer) bool {
	ok := true

	for _, item := range p.items {
		rep := newReport(stderr, repos(item.ws))
		removed := true

		for _, member := range item.ws.Members {
			if !member.Worktree {
				continue
			}

			detail, err := p.removeMember(ctx, item.ws, member)
			if err != nil {
				rep.line(member.Repo.ID, "failed", err.Error())
				removed = false

				continue
			}

			rep.line(member.Repo.ID, "removed", detail)
		}

		// A failed member keeps its worktree, so the directory stays for the
		// next run.
		if removed && p.project.IsGroup() {
			if err := p.removeDir(item); err != nil {
				rep.notef("soto: %v", err)
				removed = false
			}
		}

		ok = ok && removed
	}

	// os.Remove deletes only an empty directory, so this removes the
	// directory of the project when its last workspace is gone.
	_ = os.Remove(p.project.WorkspacesDir())

	return ok
}

func repos(ws Workspace) []config.Project {
	repos := make([]config.Project, 0, len(ws.Members))
	for _, member := range ws.Members {
		repos = append(repos, member.Repo)
	}

	return repos
}

func (p *RemovePlan) removeMember(ctx context.Context, ws Workspace, member Member) (string, error) {
	r := git.Repo{Dir: member.Repo.Path}

	if err := r.RemoveWorktree(ctx, member.Dir, p.opts.Force); err != nil {
		return "", err
	}

	// A worktree that the user moved to another branch does not decide about
	// the branch of the workspace or about its own branch.
	if !member.on(ws.Branch) {
		return fmt.Sprintf("worktree on %s", checkout(member)), nil
	}

	remove, note, err := decideBranch(ctx, r, member.Repo, ws.Branch, p.opts.Branches)
	if err == nil && remove {
		err = r.DeleteBranch(ctx, ws.Branch)
	}

	if err != nil {
		return "", fmt.Errorf("removed the worktree, but not the branch %q: %w", ws.Branch, err)
	}

	return fmt.Sprintf("%s, branch %s", ws.Branch, note), nil
}

// decideBranch reports whether remove deletes the local branch, and the note
// for the report.
func decideBranch(ctx context.Context, r git.Repo, repo config.Project, branch string, policy BranchPolicy) (remove bool, note string, err error) {
	base, err := findBase(ctx, r, repo)
	if err != nil {
		return false, "", err
	}

	switch {
	case branch == base.branch:
		return false, "kept (base branch)", nil
	case policy == BranchesKeep:
		return false, "kept", nil
	case base.unknown:
		return false, "kept (unknown base)", nil
	case policy == BranchesDelete:
		return true, "deleted", nil
	}

	merged, err := branchIsMerged(ctx, r, base.ref, branch)
	if err != nil {
		return false, "", err
	}

	if !merged {
		return false, "kept (unmerged)", nil
	}

	return true, "deleted", nil
}

// baseBranch is the branch that remove compares a branch with. It is empty
// when a repository that uses no remote has a detached HEAD and no key base.
type baseBranch struct {
	branch string
	// ref is the full ref name. It is a local branch when the repository uses
	// no remote.
	ref string
	// unknown is true when the repository uses a remote and nothing names its
	// default branch, so any branch can be the base branch.
	unknown bool
}

func findBase(ctx context.Context, r git.Repo, repo config.Project) (baseBranch, error) {
	remote, err := Remote(ctx, repo)
	if errors.Is(err, errAmbiguousRemote) {
		return baseBranch{unknown: true}, nil
	}
	if err != nil {
		return baseBranch{}, err
	}

	useRemote := remote != ""
	if useRemote {
		unused, err := neverContacted(ctx, r, remote)
		if err != nil {
			return baseBranch{}, err
		}

		useRemote = !unused
	}

	branch := repo.Base

	switch {
	case branch != "":
	case useRemote:
		branch, _ = r.RemoteDefaultBranch(ctx, remote)
	default:
		branch, _ = r.CurrentBranch(ctx)
	}

	if branch == "" {
		return baseBranch{unknown: useRemote}, nil
	}

	if !useRemote {
		return baseBranch{branch: branch, ref: git.LocalRef(branch)}, nil
	}

	return baseBranch{branch: branch, ref: git.RemoteRef(remote, branch)}, nil
}

// branchIsMerged reports whether deleting the local branch loses no change:
// its tip is reachable from the base or from its upstream, or merging it into
// the base would add nothing. base is a full ref name, or empty.
func branchIsMerged(ctx context.Context, r git.Repo, base, branch string) (bool, error) {
	tip := git.LocalRef(branch)

	var targets []string

	if exists, _ := r.RefExists(ctx, base); base != "" && exists {
		targets = append(targets, base)
	}

	if upstream, ok := r.Upstream(ctx, branch); ok {
		targets = append(targets, upstream)
	}

	for _, target := range targets {
		reachable, err := r.IsAncestor(ctx, tip, target)
		if err != nil || reachable {
			return reachable, err
		}
	}

	if len(targets) == 0 || targets[0] != base {
		return false, nil
	}

	return r.MergeAddsNothing(ctx, base, tip)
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

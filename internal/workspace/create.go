package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

// CreateOptions are the options of `soto create`.
type CreateOptions struct {
	// Base is the ref that a new branch starts from. When it is empty, the
	// base comes from the project or from the remote.
	Base    string
	NoFetch bool
	Setup   SetupPolicy
}

// CreateAction is what create does to get the worktree of one repository.
type CreateAction int

const (
	// KeepWorktree does nothing, because the worktree exists.
	KeepWorktree CreateAction = iota + 1
	// ReuseBranch adds a worktree for the local branch.
	ReuseBranch
	// TrackBranch creates a local branch that tracks the branch on the remote.
	TrackBranch
	// CreateBranch creates the branch from the base.
	CreateBranch
)

// CreatePlan is the result of a check step that found no problem.
type CreatePlan struct {
	// Dir is the workspace directory.
	Dir     string
	project config.Project
	branch  string
	setup   SetupPolicy
	members []memberPlan
}

type memberPlan struct {
	source source
	// dir is where the worktree belongs.
	dir    string
	action CreateAction
	// remote is the name of the remote, or empty when there is none.
	remote string
	// from is where the branch comes from, as the report shows it.
	from string
	// start is the commit that the base of a new branch resolved to.
	start string
	// outdated is the reason why the result can be out of date, or nil.
	outdated error
}

// PlanCreate runs the check step of create for every repository of the
// project. It creates no worktree and no branch. The error joins a CheckError
// for each repository with a failed check.
func (m Manager) PlanCreate(ctx context.Context, p config.Project, branch string, opts CreateOptions) (*CreatePlan, error) {
	valid, err := m.repo("").ValidBranchName(ctx, branch)
	if err != nil {
		return nil, err
	}

	if !valid {
		return nil, fmt.Errorf("%q is not a valid branch name", branch)
	}

	type result struct {
		member memberPlan
		err    error
	}

	dir := workspaceDir(p, branch)

	results := mapAtOnce(p.Repos, func(repo config.Repository) result {
		member, err := m.checkMember(ctx, p, repo, branch, opts)

		return result{member: member, err: err}
	})

	var errs []error

	if p.Group {
		errs = append(errs, checkGroupDir(dir))
	}

	members := make([]memberPlan, 0, len(results))

	for i, result := range results {
		if result.err != nil {
			errs = append(errs, &CheckError{Subject: p.Repos[i].ID, Err: result.err})

			continue
		}

		members = append(members, result.member)
	}

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	// The workspace of a repository project can already exist in another
	// directory.
	if !p.Group {
		dir = members[0].dir
	}

	return &CreatePlan{Dir: dir, project: p, branch: branch, setup: opts.Setup, members: members}, nil
}

// checkGroupDir checks the directory that contains the worktrees of a group
// workspace.
func checkGroupDir(dir string) error {
	info, err := os.Lstat(dir)
	if err == nil && !info.IsDir() {
		return fmt.Errorf("%s exists and is not a directory", dir)
	}

	return nil
}

// checkMember runs the checks of one repository and returns what create must do
// there. The error joins every failed check.
func (m Manager) checkMember(ctx context.Context, p config.Project, repo config.Repository, branch string, opts CreateOptions) (memberPlan, error) {
	s := m.source(repo)

	worktrees, err := s.worktrees(ctx)
	if err != nil {
		return memberPlan{}, err
	}

	dir, err := m.destinationDir(p, repo, worktrees, branch)
	if err != nil {
		return memberPlan{}, err
	}

	var errs []error

	remote, err := s.inspectRemote(ctx, branch, opts)
	if err != nil {
		errs = append(errs, err)
		// The local records still let the other checks run, so that one run
		// reports every failed check.
		remote = s.recordedOrNone(ctx, branch)
	}

	exists, err := inspectDestination(worktrees, dir, branch).check(repo, branch)
	if err != nil {
		errs = append(errs, err)
	}

	local, err := s.repo.RefExists(ctx, git.LocalRef(branch))
	if err != nil {
		errs = append(errs, err)
	}

	plan := memberPlan{source: s, dir: dir, remote: remote.name, action: chooseAction(exists, local, remote.hasBranch)}

	switch plan.action {
	case KeepWorktree, ReuseBranch:
		// The result does not depend on the remote.
	case TrackBranch:
		plan.from = remote.name + "/" + branch
		plan.outdated = remote.unreachable
	case CreateBranch:
		plan.outdated = remote.unreachable

		plan.from, plan.start, err = s.resolveBase(ctx, opts.Base, remote)
		if err != nil {
			errs = append(errs, err)
		}
	}

	if err := errors.Join(errs...); err != nil {
		// The failed contact can be the reason for the other failed checks.
		return memberPlan{}, errors.Join(remote.unreachable, err)
	}

	return plan, nil
}

// destinationDir returns where the worktree of repo belongs: in a repository
// project, the workspace that the branch already has, and otherwise the place
// that the layout gives it.
func (m Manager) destinationDir(p config.Project, repo config.Repository, worktrees []git.Worktree, branch string) (string, error) {
	dir := memberDir(p, workspaceDir(p, branch), repo)
	if p.Group {
		return dir, nil
	}

	ws, err := workspaceOn(p, m.repositoryWorkspaces(p, worktrees), branch)
	if _, missing := errors.AsType[*NotFoundError](err); missing {
		return dir, nil
	}

	return ws.Dir, err
}

// chooseAction returns the first case of create that applies: the worktree
// exists, a local branch exists, the remote has the branch, or none of them.
func chooseAction(worktree, local, onRemote bool) CreateAction {
	switch {
	case worktree:
		return KeepWorktree
	case local:
		return ReuseBranch
	case onRemote:
		return TrackBranch
	}

	return CreateBranch
}

// destination is what Git and the disk have for a worktree that create must
// add.
type destination struct {
	dir string
	// onBranch is the worktree that has the branch, or nil.
	onBranch *git.Worktree
	// atDir is the worktree that Git lists at dir, or nil.
	atDir *git.Worktree
	// exists reports whether dir is a directory.
	exists bool
	// free reports whether Git can add a worktree at dir.
	free bool
}

func inspectDestination(worktrees []git.Worktree, dir, branch string) destination {
	d := destination{dir: dir, exists: isDir(dir), free: git.IsFree(dir)}

	for i, worktree := range worktrees {
		if d.onBranch == nil && worktree.Branch == branch {
			d.onBranch = &worktrees[i]
		}

		if d.atDir == nil && samePath(worktree.Path, dir) {
			d.atDir = &worktrees[i]
		}
	}

	return d
}

// check reports whether the worktree of the branch already exists at the
// destination. It fails when the branch is checked out elsewhere or when
// something else uses the directory.
func (d destination) check(repo config.Repository, branch string) (bool, error) {
	switch {
	case d.onBranch != nil && d.onBranch != d.atDir:
		return false, fmt.Errorf("branch %q is checked out in %s", branch, d.onBranch.Path)
	case d.onBranch != nil && !d.exists:
		return false, &DeletedDirError{Dir: d.dir, RepoPath: repo.Path}
	case d.onBranch != nil:
		return true, nil
	case d.atDir != nil && d.atDir.Branch == "":
		return false, fmt.Errorf("%s is used by a worktree with a detached HEAD", d.dir)
	case d.atDir != nil:
		return false, fmt.Errorf("%s is used by branch %q", d.dir, d.atDir.Branch)
	case !d.free:
		return false, fmt.Errorf("%s exists and is not a worktree of %s", d.dir, repo.Path)
	}

	return false, nil
}

// resolveBase returns the name of the base that a new branch starts from, as
// the report shows it, and the commit that the base names.
func (s source) resolveBase(ctx context.Context, baseOption string, remote remoteAnswer) (name, commit string, err error) {
	if remote.baseMissing {
		return "", "", s.baseErrorf("the base branch %q does not exist on the remote %q", s.Base, remote.name)
	}

	name, ref := baseOption, baseOption

	if baseOption == "" {
		base, err := s.baseBranch(ctx, remote.remoteState)
		if err != nil {
			return "", "", err
		}

		if base.name == "" {
			return "", "", s.baseErrorf("cannot determine the base of the new branch")
		}

		name, ref = base.String(), base.ref()
	}

	commit, err = s.repo.ResolveCommit(ctx, ref)
	if err != nil {
		return "", "", err
	}

	if commit == "" {
		return "", "", s.baseErrorf("the base %q does not resolve to a commit", name)
	}

	return name, commit, nil
}

func (s source) baseErrorf(format string, args ...any) error {
	return &BaseError{Reason: fmt.Sprintf(format, args...), File: s.File()}
}

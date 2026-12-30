package workspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

// CreateOptions are the options of `soto create`.
type CreateOptions struct {
	Branch string
	// Base is the ref that a new branch starts from. When it is empty, the
	// base comes from the project or from the remote.
	Base    string
	NoFetch bool
	NoSetup bool
}

// CreatePlan is the result of a check step that found no problem.
type CreatePlan struct {
	// Dir is the workspace directory.
	Dir     string
	project config.Project
	opts    CreateOptions
	members []memberPlan
}

type memberPlan struct {
	source source
	// dir is where the worktree belongs.
	dir string
	// status is the case of create that applies to the repository.
	status Status
	// remote is the name of the remote, or empty when there is none.
	remote string
	// from is where the branch comes from, as the report shows it.
	from string
	// start is the commit that the base of a new branch resolved to.
	start string
	// warning says that the result can be out of date. It is nil when there is
	// nothing to warn about.
	warning error
}

// PlanCreate runs the check step of create for every repository of the
// project. It creates no worktree and no branch. The error joins every
// failed check.
func PlanCreate(ctx context.Context, p config.Project, opts CreateOptions) (*CreatePlan, error) {
	valid, err := git.ValidBranchName(ctx, opts.Branch)
	if err != nil {
		return nil, err
	}

	if !valid {
		return nil, fmt.Errorf("%q is not a valid branch name", opts.Branch)
	}

	plan := &CreatePlan{
		Dir:     workspaceDir(p, opts.Branch),
		project: p,
		opts:    opts,
		members: make([]memberPlan, len(p.Repos)),
	}

	// The first error is the one of the workspace directory.
	errs := make([]error, 1+len(p.Repos))
	if info, err := os.Lstat(plan.Dir); p.Group && err == nil && !info.IsDir() {
		errs[0] = fmt.Errorf("%s exists and is not a directory", plan.Dir)
	}

	// The check of each member contacts its remote, so the members run at the
	// same time.
	var wg sync.WaitGroup

	for i, repo := range p.Repos {
		wg.Go(func() {
			plan.members[i], errs[1+i] = checkMember(ctx, repo, memberDir(p, plan.Dir, repo), opts)
		})
	}

	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	return plan, nil
}

// checkMember runs the checks of one repository. The error joins every failed
// check, and each one names the repository.
func checkMember(ctx context.Context, repo config.Repository, dir string, opts CreateOptions) (memberPlan, error) {
	s := newSource(repo)
	plan := memberPlan{source: s, dir: dir}

	worktrees, err := s.worktrees(ctx)
	if err != nil {
		return plan, joinChecks(repo.ID, err)
	}

	var errs []error

	remote, err := s.inspectRemote(ctx, opts)
	if err != nil {
		errs = append(errs, err)
	}

	plan.remote = remote.name

	exists, err := checkDestination(worktrees, repo, dir, opts.Branch)
	if err != nil {
		errs = append(errs, err)
	}

	local, err := s.git.RefExists(ctx, git.LocalRef(opts.Branch))
	if err != nil {
		errs = append(errs, err)
	}

	switch {
	case exists:
		plan.status = StatusExists
	case local:
		plan.status = StatusReused
	case remote.hasBranch:
		plan.status = StatusTracked
		plan.from = remote.name + "/" + opts.Branch
	default:
		plan.status = StatusCreated

		plan.from, plan.start, err = s.resolveBase(ctx, opts.Base, remote)
		if err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		// The failed contact can be the reason for the other failed checks.
		return plan, joinChecks(repo.ID, append([]error{remote.unreachable}, errs...)...)
	}

	if remote.unreachable != nil && plan.from != "" {
		plan.warning = outdatedWarning(remote.unreachable)
	}

	return plan, nil
}

// checkDestination reports whether the worktree of the branch already exists
// at dir. It fails when the branch is checked out elsewhere or when something
// else uses dir.
func checkDestination(worktrees []git.Worktree, repo config.Repository, dir, branch string) (bool, error) {
	for _, worktree := range worktrees {
		if worktree.Branch != branch {
			continue
		}

		switch {
		case !samePath(worktree.Path, dir):
			return false, fmt.Errorf("branch %q is checked out in %s", branch, worktree.Path)
		case !isDir(dir):
			return false, deletedDirError(dir, repo)
		}

		return true, nil
	}

	for _, worktree := range worktrees {
		if !samePath(worktree.Path, dir) {
			continue
		}

		if worktree.Branch == "" {
			return false, fmt.Errorf("%s is used by a worktree with a detached HEAD", dir)
		}

		return false, fmt.Errorf("%s is used by branch %q", dir, worktree.Branch)
	}

	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(entries) == 0) {
		return false, nil
	}

	return false, fmt.Errorf("%s exists and is not a worktree of %s", dir, repo.Path)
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

	commit, ok, err := s.git.ResolveCommit(ctx, ref)
	if err != nil {
		return "", "", err
	}

	if !ok {
		return "", "", s.baseErrorf("the base %q does not resolve to a commit", name)
	}

	return name, commit, nil
}

func (s source) baseErrorf(format string, args ...any) error {
	return &BaseError{Reason: fmt.Sprintf(format, args...), File: s.File()}
}

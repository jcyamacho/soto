package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

const defaultRemote = "origin"

// source is a source repository. It chooses the remote and the base branch, so
// that create and remove always agree on them.
type source struct {
	config.Repository
	repo git.Repo
}

func (m Manager) source(repo config.Repository) source {
	return source{Repository: repo, repo: m.repo(repo.Path)}
}

// worktrees lists the worktrees of the repository after it made sure that the
// path is the main worktree of a repository.
func (s source) worktrees(ctx context.Context) ([]git.Worktree, error) {
	_, err := os.Stat(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("path %s does not exist", s.Path)
	}
	if err != nil {
		return nil, err
	}

	worktrees, err := s.repo.Worktrees(ctx)
	if errors.Is(err, git.ErrNotRepository) {
		return nil, fmt.Errorf("path %s is not a Git repository that soto can use: %w", s.Path, err)
	}
	if err != nil {
		return nil, err
	}

	main := worktrees[0]

	switch {
	case main.Bare:
		return nil, fmt.Errorf("path %s is a bare repository, which soto does not support", s.Path)
	case !samePath(main.Path, s.Path):
		return nil, fmt.Errorf("path %s is not the main worktree of its repository, which is %s", s.Path, main.Path)
	}

	return worktrees, nil
}

// remoteName chooses the remote that soto uses. The name is empty when the
// repository has no such remote. The error is an AmbiguousRemoteError when
// nothing shows which remote to use.
func (s source) remoteName(ctx context.Context) (string, error) {
	remotes, err := s.repo.Remotes(ctx)
	if err != nil {
		return "", err
	}

	name := cmp.Or(s.Remote, defaultRemote)

	switch {
	case slices.Contains(remotes, name):
		return name, nil
	case s.Remote != "" || len(remotes) == 0:
		return "", nil
	case len(remotes) == 1:
		return remotes[0], nil
	}

	return "", &AmbiguousRemoteError{Remotes: remotes, File: s.File()}
}

// remoteState is what soto knows about the remote of a repository.
type remoteState struct {
	// name is empty when the repository has no remote.
	name string
	// empty is true when the remote has no branch as far as soto knows.
	empty bool
	// defaultBranch is empty when nothing names it.
	defaultBranch string
}

// inUse reports whether the repository works with the branches of its remote.
// Otherwise it works only with its local branches.
func (r remoteState) inUse() bool { return r.name != "" && !r.empty }

// recordedRemote returns what Git knows locally about the remote. Git has no
// branch of a remote that the user added and has not pushed to or fetched
// from.
func (s source) recordedRemote(ctx context.Context, name string) (remoteState, error) {
	if name == "" {
		return remoteState{}, nil
	}

	_, onRemote, err := s.repo.Branches(ctx, name)
	if err != nil {
		return remoteState{}, err
	}

	defaultBranch, err := s.repo.RemoteDefaultBranch(ctx, name)
	if err != nil {
		return remoteState{}, err
	}

	return remoteState{name: name, empty: len(onRemote) == 0, defaultBranch: defaultBranch}, nil
}

// baseBranch is the branch that new branches start from and that remove
// compares a branch with.
type baseBranch struct {
	// name is empty when nothing names the base branch.
	name string
	// remote is empty when the base branch is a local branch.
	remote string
}

// String returns the short name that the reports show.
func (b baseBranch) String() string {
	if b.remote == "" {
		return b.name
	}

	return b.remote + "/" + b.name
}

// ref returns the full ref name, because Git prefers a tag when a tag and a
// branch have the same short name.
func (b baseBranch) ref() string {
	if b.remote == "" {
		return git.LocalRef(b.name)
	}

	return git.RemoteRef(b.remote, b.name)
}

// chooseBase applies the rule for the base branch: the branch that the key base
// names, or else the default branch of the remote, or else the current branch
// of a repository that uses no remote.
func chooseBase(configured string, remote remoteState, current string) baseBranch {
	if remote.inUse() {
		return baseBranch{name: cmp.Or(configured, remote.defaultBranch), remote: remote.name}
	}

	return baseBranch{name: cmp.Or(configured, current)}
}

func (s source) baseBranch(ctx context.Context, remote remoteState) (baseBranch, error) {
	current, err := s.repo.CurrentBranch(ctx)
	if err != nil {
		return baseBranch{}, err
	}

	return chooseBase(s.Base, remote, current), nil
}

// recordedBase is the base branch according to what Git has locally. It has no
// name in a repository that uses no remote and has a detached HEAD.
type recordedBase struct {
	baseBranch
	// unknown is true when the repository uses a remote and nothing names its
	// default branch. Any branch can then be the base branch.
	unknown bool
	// commit is the tip of the base branch. It is empty when the base branch has
	// no name or does not exist.
	commit string
}

func (s source) recordedBase(ctx context.Context) (recordedBase, error) {
	name, err := s.remoteName(ctx)
	if _, ok := errors.AsType[*AmbiguousRemoteError](err); ok {
		return recordedBase{unknown: true}, nil
	}
	if err != nil {
		return recordedBase{}, err
	}

	remote, err := s.recordedRemote(ctx, name)
	if err != nil {
		return recordedBase{}, err
	}

	base, err := s.baseBranch(ctx, remote)
	if err != nil {
		return recordedBase{}, err
	}

	if base.name == "" {
		return recordedBase{unknown: remote.inUse()}, nil
	}

	commit, err := s.repo.ResolveCommit(ctx, base.ref())
	if err != nil {
		return recordedBase{}, err
	}

	return recordedBase{baseBranch: base, commit: commit}, nil
}

// Branches returns the names of the local branches and of the branches that Git
// knows on the remote, for every repository of the project. They are sorted and
// have no duplicates.
func (m Manager) Branches(ctx context.Context, p config.Project) ([]string, error) {
	var all []string

	for _, repo := range p.Repos {
		s := m.source(repo)

		remote, err := s.remoteName(ctx)
		if err != nil {
			return nil, err
		}

		local, onRemote, err := s.repo.Branches(ctx, remote)
		if err != nil {
			return nil, err
		}

		all = slices.Concat(all, local, onRemote)
	}

	slices.Sort(all)

	return slices.Compact(all), nil
}

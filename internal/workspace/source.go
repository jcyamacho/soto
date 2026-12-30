package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

const defaultRemote = "origin"

// errAmbiguousRemote reports a repository whose remotes do not show which one
// soto must use.
var errAmbiguousRemote = errors.New("cannot choose a remote")

// source is a source repository. It owns the rules that choose the remote and
// the base branch, so that create and remove always agree on them.
type source struct {
	config.Repository
	git git.Repo
}

func newSource(repo config.Repository) source {
	return source{Repository: repo, git: git.Repo{Dir: repo.Path}}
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

	worktrees, err := s.git.Worktrees(ctx)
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
// repository has no such remote.
func (s source) remoteName(ctx context.Context) (string, error) {
	remotes, err := s.git.Remotes(ctx)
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

	return "", fmt.Errorf("%w: none of the remotes %s is named %s; set remote in %s",
		errAmbiguousRemote, strings.Join(remotes, ", "), defaultRemote, s.File())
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
	state := remoteState{name: name}
	if name == "" {
		return state, nil
	}

	_, onRemote, err := s.git.Branches(ctx, name)
	if err != nil {
		return state, err
	}

	state.empty = len(onRemote) == 0
	state.defaultBranch, _, err = s.git.RemoteDefaultBranch(ctx, name)

	return state, err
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

// baseBranch applies the rule for the base branch: the key base, or else the
// default branch of the remote, or else the current branch of a repository that
// uses no remote.
func (s source) baseBranch(ctx context.Context, remote remoteState) (baseBranch, error) {
	if remote.inUse() {
		return baseBranch{name: cmp.Or(s.Base, remote.defaultBranch), remote: remote.name}, nil
	}

	if s.Base != "" {
		return baseBranch{name: s.Base}, nil
	}

	current, _, err := s.git.CurrentBranch(ctx)

	return baseBranch{name: current}, err
}

// Branches returns the names of the local branches and of the branches that Git
// knows on the remote, for every repository of the project. They are sorted and
// have no duplicates.
func Branches(ctx context.Context, p config.Project) ([]string, error) {
	var all []string

	for _, repo := range p.Repos {
		s := newSource(repo)

		remote, err := s.remoteName(ctx)
		if err != nil {
			return nil, err
		}

		local, onRemote, err := s.git.Branches(ctx, remote)
		if err != nil {
			return nil, err
		}

		all = slices.Concat(all, local, onRemote)
	}

	slices.Sort(all)

	return slices.Compact(all), nil
}

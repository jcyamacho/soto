package workspace

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jcyamacho/soto/internal/git"
)

const defaultRemote = "origin"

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

// remoteAnswer is what create knows about the remote after the fetch, or from
// the local records when soto does not contact the remote.
type remoteAnswer struct {
	remoteState
	// hasBranch is true when the remote has the branch of the workspace.
	hasBranch bool
	// baseMissing is true when the remote answered that it does not have the
	// branch of the key base.
	baseMissing bool
	// unreachable is the reason why the remote gave no answer. The other fields
	// then come from the local records.
	unreachable error
}

// inspectRemote asks the remote about the branch and its base, and fetches
// them.
func (s source) inspectRemote(ctx context.Context, branch string, opts CreateOptions) (remoteAnswer, error) {
	name, err := s.remoteName(ctx)
	if err != nil || name == "" {
		return remoteAnswer{}, err
	}

	if opts.NoFetch {
		return s.recordedAnswer(ctx, name, branch)
	}

	query := []string{branch}
	if base := baseOnRemote(name, opts.Base, s.Base); base != "" {
		query = append(query, base)
	}

	info, unreachable, err := s.askRemote(ctx, name, query)
	if err != nil {
		return remoteAnswer{}, err
	}

	if unreachable == nil {
		return s.fetch(ctx, name, info, branch, opts.Base)
	}

	answer, err := s.recordedAnswer(ctx, name, branch)
	if err != nil {
		return remoteAnswer{}, err
	}

	answer.unreachable = unreachable

	return answer, nil
}

// askRemote asks the remote for its default branch and for the given branches.
// unreachable is the reason why the remote gave no answer. An interruption says
// nothing about the remote, so it is an error.
func (s source) askRemote(ctx context.Context, name string, branches []string) (info git.RemoteInfo, unreachable, err error) {
	info, err = s.repo.LsRemote(ctx, name, branches...)
	if err == nil {
		return info, nil, nil
	}

	if ctx.Err() != nil {
		return git.RemoteInfo{}, nil, err
	}

	return git.RemoteInfo{}, fmt.Errorf("cannot reach remote %q: %w", name, err), nil
}

// recordedAnswer answers from what Git knows locally about the remote.
func (s source) recordedAnswer(ctx context.Context, name, branch string) (remoteAnswer, error) {
	state, err := s.recordedRemote(ctx, name)
	if err != nil {
		return remoteAnswer{}, err
	}

	hasBranch, err := s.repo.RefExists(ctx, git.RemoteRef(name, branch))
	if err != nil {
		return remoteAnswer{}, err
	}

	return remoteAnswer{remoteState: state, hasBranch: hasBranch}, nil
}

// recordedOrNone is recordedAnswer for a repository whose check already failed.
// Without local records, it answers like a repository that has no remote.
func (s source) recordedOrNone(ctx context.Context, branch string) remoteAnswer {
	name, err := s.remoteName(ctx)
	if err != nil || name == "" {
		return remoteAnswer{}
	}

	answer, err := s.recordedAnswer(ctx, name, branch)
	if err != nil {
		return remoteAnswer{}
	}

	return answer
}

// fetch fetches the base branch, and the branch of a workspace when branch is not
// empty. info is the answer of the remote.
func (s source) fetch(ctx context.Context, name string, info git.RemoteInfo, branch, baseOption string) (remoteAnswer, error) {
	if info.DefaultBranch == "" {
		hasBranches, err := s.repo.RemoteHasBranches(ctx, name)
		if err != nil {
			return remoteAnswer{}, fmt.Errorf("cannot read the branches of remote %q: %w", name, err)
		}

		if !hasBranches {
			return remoteAnswer{name: name, empty: true}, nil
		}
	}

	base := baseOnRemote(name, baseOption, cmp.Or(s.Base, info.DefaultBranch))

	if err := s.repo.Fetch(ctx, name, branchesToFetch(info, base, branch)...); err != nil {
		return remoteAnswer{}, fmt.Errorf("cannot fetch from remote %q: %w", name, err)
	}

	defaultBranch, err := s.updateDefaultBranch(ctx, name, info.DefaultBranch)
	if err != nil {
		return remoteAnswer{}, err
	}

	return remoteAnswer{
		name:          name,
		defaultBranch: defaultBranch,
		hasBranch:     info.Branches[branch],
		baseMissing:   baseOption == "" && s.Base != "" && !info.Branches[s.Base],
	}, nil
}

// fetchBase fetches the base branch, so that Git knows the merges that happened
// on the remote. unreachable is the reason why the remote gave no answer.
func (s source) fetchBase(ctx context.Context) (unreachable, err error) {
	if _, err := s.worktrees(ctx); err != nil {
		return nil, err
	}

	name, err := s.remoteName(ctx)
	if err != nil || name == "" {
		return nil, err
	}

	var query []string
	if s.Base != "" {
		query = append(query, s.Base)
	}

	info, unreachable, err := s.askRemote(ctx, name, query)
	if err != nil || unreachable != nil {
		return unreachable, err
	}

	_, err = s.fetch(ctx, name, info, "", "")

	return nil, err
}

// baseOnRemote returns the branch on the remote that a new branch starts from:
// the one that the option --base names, or fallback without the option. It is
// empty when the option names something else, such as a tag or a commit.
func baseOnRemote(remote, option, fallback string) string {
	if option == "" {
		return fallback
	}

	branch, ok := strings.CutPrefix(option, remote+"/")
	if !ok {
		return ""
	}

	return branch
}

// branchesToFetch returns the base of a new branch and the branch itself, as
// far as the remote has them.
func branchesToFetch(info git.RemoteInfo, base, branch string) []string {
	var branches []string

	if base != "" && (base == info.DefaultBranch || info.Branches[base]) {
		branches = append(branches, base)
	}

	if branch != base && info.Branches[branch] {
		branches = append(branches, branch)
	}

	return branches
}

// updateDefaultBranch records the default branch that the remote reported, and
// returns it. When the remote reported none, it returns the recorded one.
func (s source) updateDefaultBranch(ctx context.Context, name, reported string) (string, error) {
	recorded, err := s.repo.RemoteDefaultBranch(ctx, name)
	if err != nil || reported == "" {
		return recorded, err
	}

	// The commands that do not contact the remote need this record to know the
	// base branch. A project with the key base does not need it.
	if s.Base != "" || reported == recorded {
		return reported, nil
	}

	// With the option --base, soto does not fetch the default branch, so its
	// remote-tracking ref can be missing.
	fetched, err := s.repo.RefExists(ctx, git.RemoteRef(name, reported))
	if err == nil && fetched {
		err = s.repo.SetRemoteDefaultBranch(ctx, name, reported)
	}
	if err != nil {
		return "", fmt.Errorf("cannot record the default branch of remote %q: %w", name, err)
	}

	return reported, nil
}

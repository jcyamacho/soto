package workspace

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jcyamacho/soto/internal/git"
)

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

// outdatedWarning explains that create continues without an answer of the
// remote.
func outdatedWarning(unreachable error) error {
	// Git explains the failure in the first lines, and gives general advice
	// after an empty line.
	reason, _, _ := strings.Cut(unreachable.Error(), "\n\n")

	return errors.New(strings.ReplaceAll(reason, "\n", "; ") + "; soto continues with what Git has locally, which can be out of date")
}

// inspectRemote asks the remote about the branch and its base, and fetches
// them.
func (s source) inspectRemote(ctx context.Context, opts CreateOptions) (remoteAnswer, error) {
	name, err := s.remoteName(ctx)
	if err != nil || name == "" {
		return remoteAnswer{}, err
	}

	if opts.NoFetch {
		return s.recordedAnswer(ctx, name, opts.Branch)
	}

	query := []string{opts.Branch}
	if base, _ := s.baseOnRemote(name, opts.Base); base != "" {
		query = append(query, base)
	}

	info, contactErr := s.git.LsRemote(ctx, name, query...)
	if contactErr != nil && ctx.Err() != nil {
		return remoteAnswer{}, contactErr
	}
	if contactErr != nil {
		answer, err := s.recordedAnswer(ctx, name, opts.Branch)
		answer.unreachable = fmt.Errorf("cannot reach remote %q: %w", name, contactErr)

		return answer, err
	}

	answer, err := s.fetch(ctx, name, info, opts)
	if err != nil {
		// The local records still let the other checks run, so that one run
		// reports every failed check.
		answer, _ = s.recordedAnswer(ctx, name, opts.Branch)
	}

	return answer, err
}

// recordedAnswer answers from what Git knows locally about the remote.
func (s source) recordedAnswer(ctx context.Context, name, branch string) (remoteAnswer, error) {
	state, err := s.recordedRemote(ctx, name)
	if err != nil {
		return remoteAnswer{remoteState: state}, err
	}

	hasBranch, err := s.git.RefExists(ctx, git.RemoteRef(name, branch))

	return remoteAnswer{remoteState: state, hasBranch: hasBranch}, err
}

// fetch fetches the branches that create needs. info is the answer of the
// remote.
func (s source) fetch(ctx context.Context, name string, info git.RemoteInfo, opts CreateOptions) (remoteAnswer, error) {
	if info.DefaultBranch == "" {
		hasBranches, err := s.git.RemoteHasBranches(ctx, name)
		if err != nil {
			return remoteAnswer{}, fmt.Errorf("cannot read the branches of remote %q: %w", name, err)
		}

		if !hasBranches {
			return remoteAnswer{name: name, empty: true}, nil
		}
	}

	if err := s.git.Fetch(ctx, name, s.branchesToFetch(name, info, opts)...); err != nil {
		return remoteAnswer{}, fmt.Errorf("cannot fetch from remote %q: %w", name, err)
	}

	defaultBranch, err := s.updateDefaultBranch(ctx, name, info.DefaultBranch)
	if err != nil {
		return remoteAnswer{}, err
	}

	return remoteAnswer{
		name:          name,
		defaultBranch: defaultBranch,
		hasBranch:     info.Branches[opts.Branch],
		baseMissing:   opts.Base == "" && s.Base != "" && !info.Branches[s.Base],
	}, nil
}

// baseOnRemote returns the branch on the remote that the base of a new branch
// names. isDefault is true when the base is the default branch of the remote,
// which only the remote can name. The result is empty when the base is a ref
// that is not a branch on the remote, such as a tag or a commit.
func (s source) baseOnRemote(name, baseOption string) (branch string, isDefault bool) {
	if baseOption != "" {
		branch, ok := strings.CutPrefix(baseOption, name+"/")
		if !ok {
			return "", false
		}

		return branch, false
	}

	return s.Base, s.Base == ""
}

// branchesToFetch returns the base of a new branch and the branch itself, as
// far as the remote has them.
func (s source) branchesToFetch(name string, info git.RemoteInfo, opts CreateOptions) []string {
	base, isDefault := s.baseOnRemote(name, opts.Base)

	switch {
	case isDefault:
		base = info.DefaultBranch
	case !info.Branches[base]:
		base = ""
	}

	var branches []string
	if base != "" {
		branches = append(branches, base)
	}
	if info.Branches[opts.Branch] && opts.Branch != base {
		branches = append(branches, opts.Branch)
	}

	return branches
}

// updateDefaultBranch records the default branch that the remote reported, and
// returns it. When the remote reported none, it returns the recorded one.
func (s source) updateDefaultBranch(ctx context.Context, name, reported string) (string, error) {
	recorded, _, err := s.git.RemoteDefaultBranch(ctx, name)
	if err != nil || reported == "" {
		return recorded, err
	}

	// remove does not contact the remote, so it needs this record to know the
	// base branch. A project with the key base does not need it.
	if s.Base != "" || reported == recorded {
		return reported, nil
	}

	// With the option --base, soto does not fetch the default branch, so its
	// remote-tracking ref can be missing.
	fetched, err := s.git.RefExists(ctx, git.RemoteRef(name, reported))
	if err == nil && fetched {
		err = s.git.SetRemoteDefaultBranch(ctx, name, reported)
	}
	if err != nil {
		return "", fmt.Errorf("cannot record the default branch of remote %q: %w", name, err)
	}

	return reported, nil
}

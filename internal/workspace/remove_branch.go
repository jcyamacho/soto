package workspace

import (
	"context"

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

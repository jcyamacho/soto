package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

// branchWork says where the work of a branch is, compared with the base branch.
type branchWork int

const (
	// workUnmerged is a branch with changes that the base branch does not have,
	// or a branch without a base branch to compare with.
	workUnmerged branchWork = iota + 1
	// workNone is a branch without commits of its own. Its tip is a commit that
	// the base branch itself once pointed to.
	workNone
	// workMerged is a branch whose own commits, or their content, are in the
	// base branch.
	workMerged
)

// isFinished reports whether the branches of a workspace, one for each
// repository, make a merged workspace. A branch without commits of its own is no
// work that is left, but it is not finished work either: a new workspace has
// only such branches.
func isFinished(branches []branchWork) bool {
	merged := false

	for _, work := range branches {
		switch work {
		case workUnmerged:
			return false
		case workMerged:
			merged = true
		case workNone:
		}
	}

	return merged
}

// baseResult is the base branch of a repository, or the reason why soto cannot
// read it.
type baseResult struct {
	base recordedBase
	err  error
}

// recordedBases reads the base branch of every repository of the workspaces
// once, by the id of the repository. Many workspaces can share a repository.
func (m Manager) recordedBases(ctx context.Context, workspaces []Workspace) map[string]baseResult {
	var repos []config.Repository
	bases := map[string]baseResult{}

	for _, ws := range workspaces {
		for _, member := range ws.Members {
			if _, seen := bases[member.Repo.ID]; !seen {
				bases[member.Repo.ID] = baseResult{}
				repos = append(repos, member.Repo)
			}
		}
	}

	results := mapParallel(repos, func(repo config.Repository) baseResult {
		base, err := m.source(repo).recordedBase(ctx)

		return baseResult{base: base, err: err}
	})

	for i, repo := range repos {
		bases[repo.ID] = results[i]
	}

	return bases
}

// isMerged reports whether the work of a workspace without uncommitted changes
// is in the base branches.
func (m Manager) isMerged(ctx context.Context, ws Workspace, bases map[string]baseResult) (bool, error) {
	branches := make([]branchWork, 0, len(ws.Members))

	for _, member := range ws.Members {
		result := bases[member.Repo.ID]
		if result.err != nil {
			return false, result.err
		}

		work, err := m.source(member.Repo).compareWithBase(ctx, result.base, ws.Branch)
		if err != nil {
			return false, err
		}

		branches = append(branches, work)
	}

	return isFinished(branches), nil
}

// compareWithBase compares a local branch with what Git has locally of the base
// branch.
func (s source) compareWithBase(ctx context.Context, base recordedBase, branch string) (branchWork, error) {
	if base.commit == "" {
		return workUnmerged, nil
	}

	tip := git.LocalRef(branch)

	reachable, err := s.repo.IsAncestor(ctx, tip, base.commit)
	if err != nil {
		return 0, err
	}

	if reachable {
		wasBase, err := s.repo.IsFirstParentAncestor(ctx, tip, base.commit)
		if err != nil {
			return 0, err
		}

		if wasBase {
			return workNone, nil
		}

		return workMerged, nil
	}

	contained, err := s.repo.MergeAddsNothing(ctx, base.commit, tip)
	if err != nil {
		return 0, err
	}

	if contained {
		return workMerged, nil
	}

	return workUnmerged, nil
}

// outdatedRepo is a repository whose remote gave no answer.
type outdatedRepo struct {
	id     string
	reason error
}

// fetchBases fetches the base branch of every repository, and returns the
// repositories whose remote gave no answer. The error joins a CheckError for
// each repository in which the fetch failed for another reason.
func (m Manager) fetchBases(ctx context.Context, repos []config.Repository) ([]outdatedRepo, error) {
	type result struct{ unreachable, err error }

	results := mapParallel(repos, func(repo config.Repository) result {
		unreachable, err := m.source(repo).fetchBase(ctx)

		return result{unreachable: unreachable, err: err}
	})

	var outdated []outdatedRepo
	var errs []error

	for i, result := range results {
		if result.err != nil {
			errs = append(errs, &CheckError{Subject: repos[i].ID, Err: result.err})
		}

		if result.unreachable != nil {
			outdated = append(outdated, outdatedRepo{id: repos[i].ID, reason: result.unreachable})
		}
	}

	return outdated, errors.Join(errs...)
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

	info, contactErr := s.repo.LsRemote(ctx, name, query...)
	if contactErr != nil && ctx.Err() != nil {
		return nil, contactErr
	}

	if contactErr != nil {
		return unreachableError(name, contactErr), nil
	}

	_, err = s.fetch(ctx, name, info, "", "")

	return nil, err
}

func unreachableError(remote string, err error) error {
	return fmt.Errorf("cannot reach remote %q: %w", remote, err)
}

package workspace

import (
	"context"
	"errors"
	"sync"
)

// shownCommits is how many commits a WorktreeContent has at most.
const shownCommits = 5

// WorktreeContent is the work in one worktree.
type WorktreeContent struct {
	// Branch is the branch of the worktree. It is empty when HEAD is detached.
	Branch string
	// Changes has the uncommitted changes and the untracked files, as the lines
	// of `git status --porcelain`.
	Changes []string
	// Commits has the last commits, the newest first. Each one is its short hash,
	// a space, and its subject.
	Commits []string
	// Err is the reason why Git cannot read a part of the content.
	Err error
}

// Inspect reads the condition of a workspace and the content of its worktrees.
// The contents have the order of ws.Members. The content of a member is empty
// when its worktree is not on disk.
func (m Manager) Inspect(ctx context.Context, ws Workspace) (Status, []WorktreeContent) {
	var status Status
	var wg sync.WaitGroup

	wg.Go(func() { status = m.Statuses(ctx, []Workspace{ws})[0] })

	contents := mapParallel(ws.Members, func(member Member) WorktreeContent {
		if member.Worktree != WorktreePresent {
			return WorktreeContent{}
		}

		return m.InspectWorktree(ctx, member.Dir)
	})

	wg.Wait()

	return status, contents
}

// InspectWorktree reads the content of the worktree at dir, which can be the main
// worktree of a repository.
func (m Manager) InspectWorktree(ctx context.Context, dir string) WorktreeContent {
	repo := m.repo(dir)

	branch, branchErr := repo.CurrentBranch(ctx)
	changes, changesErr := repo.Changes(ctx)
	commits, commitsErr := repo.LastCommits(ctx, shownCommits)

	return WorktreeContent{
		Branch:  branch,
		Changes: changes,
		Commits: commits,
		Err:     errors.Join(branchErr, changesErr, commitsErr),
	}
}

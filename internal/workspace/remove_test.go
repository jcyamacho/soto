package workspace

import (
	"errors"
	"slices"
	"testing"
)

func TestDecideBranch(t *testing.T) {
	t.Parallel()

	main := baseBranch{name: "main", remote: "origin"}

	tests := []struct {
		name   string
		branch string
		policy BranchPolicy
		facts  branchFacts
		want   BranchOutcome
	}{
		{name: "merged", branch: "x", facts: branchFacts{base: main, merged: true}, want: BranchDeleted},
		{name: "unmerged", branch: "x", facts: branchFacts{base: main}, want: BranchUnmerged},
		{name: "unmerged with delete", branch: "x", policy: DeleteBranches, facts: branchFacts{base: main}, want: BranchDeleted},
		{name: "merged with keep", branch: "x", policy: KeepBranches, facts: branchFacts{base: main, merged: true}, want: BranchKept},
		{name: "base branch", branch: "main", facts: branchFacts{base: main, merged: true}, want: BranchIsBase},
		{name: "base branch with delete", branch: "main", policy: DeleteBranches, facts: branchFacts{base: main}, want: BranchIsBase},
		{name: "unknown base", branch: "x", facts: branchFacts{baseUnknown: true, merged: true}, want: BranchBaseUnknown},
		{name: "unknown base with delete", branch: "x", policy: DeleteBranches, facts: branchFacts{baseUnknown: true}, want: BranchBaseUnknown},
		{name: "no base branch", branch: "x", facts: branchFacts{merged: true}, want: BranchDeleted},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := decideBranch(test.branch, test.policy, test.facts); got != test.want {
				t.Errorf("got outcome %d, want %d", got, test.want)
			}
		})
	}
}

func TestWorktreeContentCheckReportsEveryReason(t *testing.T) {
	t.Parallel()

	onBranch := Member{Worktree: WorktreePresent, Dir: "/root/x", Branch: "x"}
	deleted := Member{Worktree: WorktreeDeleted, Dir: "/root/x", Branch: "x"}
	moved := Member{Worktree: WorktreePresent, Dir: "/root/x", Branch: "y"}

	tests := []struct {
		name    string
		member  Member
		content worktreeContent
		want    []ForceReason
	}{
		{name: "clean", member: onBranch},
		{name: "deleted directory", member: deleted, want: []ForceReason{ForceDeletedDir}},
		{
			name:    "unreadable on another branch",
			member:  moved,
			content: worktreeContent{unreadable: errors.New("broken index")},
			want:    []ForceReason{ForceOtherBranch, ForceUnreadable},
		},
		{
			name:    "changes and submodules",
			member:  onBranch,
			content: worktreeContent{dirty: true, submodules: true},
			want:    []ForceReason{ForceDirty, ForceSubmodules},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := forceReasons(t, test.content.check(test.member, "x")); !slices.Equal(got, test.want) {
				t.Errorf("got reasons %v, want %v", got, test.want)
			}
		})
	}
}

// forceReasons returns the reasons of the ForceErrors that err joins.
func forceReasons(t *testing.T, err error) []ForceReason {
	t.Helper()

	if err == nil {
		return nil
	}

	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("got error %v, want joined errors", err)
	}

	var reasons []ForceReason

	for _, reason := range joined.Unwrap() {
		forced, ok := errors.AsType[*ForceError](reason)
		if !ok {
			t.Fatalf("got error %v, want a ForceError", reason)
		}

		reasons = append(reasons, forced.Reason)
	}

	return reasons
}

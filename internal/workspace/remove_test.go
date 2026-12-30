package workspace

import (
	"errors"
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

func TestWorktreeStateCheckReportsEveryReason(t *testing.T) {
	t.Parallel()

	onBranch := Member{Worktree: true, Dir: "/root/x", Branch: "x"}
	moved := Member{Worktree: true, Dir: "/root/x", Branch: "y"}

	tests := []struct {
		name  string
		state worktreeState
		want  []string
	}{
		{name: "clean", state: worktreeState{member: onBranch}},
		{name: "missing directory", state: worktreeState{member: onBranch, dirMissing: true}, want: []string{"its directory is missing"}},
		{
			name:  "all reasons",
			state: worktreeState{member: moved, dirty: true, submodules: true},
			want:  []string{`is on branch "y"`, "uncommitted changes", "submodules"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			err := test.state.check("x")

			if len(test.want) == 0 {
				wantError(t, err, "")

				return
			}

			for _, want := range test.want {
				wantError(t, err, want)
			}

			if _, ok := errors.AsType[*ForceError](err); !ok {
				t.Errorf("got error %v, want a ForceError", err)
			}
		})
	}
}

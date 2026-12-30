package workspace

import (
	"slices"
	"strings"
	"testing"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

func TestChooseActionTakesFirstCaseThatApplies(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                      string
		worktree, local, onRemote bool
		want                      CreateAction
	}{
		{name: "worktree exists", worktree: true, local: true, onRemote: true, want: KeepWorktree},
		{name: "local branch", local: true, onRemote: true, want: ReuseBranch},
		{name: "branch on the remote", onRemote: true, want: TrackBranch},
		{name: "new branch", want: CreateBranch},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := chooseAction(test.worktree, test.local, test.onRemote); got != test.want {
				t.Errorf("got action %d, want %d", got, test.want)
			}
		})
	}
}

func TestDestinationCheck(t *testing.T) {
	t.Parallel()

	const dir = "/root/api/x"

	here := &git.Worktree{Path: dir, Branch: "x"}
	elsewhere := &git.Worktree{Path: "/other", Branch: "x"}

	tests := []struct {
		name    string
		dest    destination
		want    bool
		wantErr string
	}{
		{name: "free", dest: destination{free: true}},
		{name: "worktree of the branch", dest: destination{onBranch: here, atDir: here, exists: true}, want: true},
		{name: "worktree without directory", dest: destination{onBranch: here, atDir: here, free: true}, wantErr: "git -C /code/api worktree prune"},
		{name: "branch elsewhere", dest: destination{onBranch: elsewhere, free: true}, wantErr: `branch "x" is checked out in /other`},
		{name: "other branch", dest: destination{atDir: &git.Worktree{Path: dir, Branch: "y"}, exists: true}, wantErr: `is used by branch "y"`},
		{name: "detached HEAD", dest: destination{atDir: &git.Worktree{Path: dir}, exists: true}, wantErr: "detached HEAD"},
		{name: "other files", dest: destination{exists: true}, wantErr: "is not a worktree of /code/api"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			test.dest.dir = dir

			got, err := test.dest.check(config.Repository{ID: "api", Path: "/code/api"}, "x")

			if got != test.want {
				t.Errorf("got %t, want %t", got, test.want)
			}

			wantError(t, err, test.wantErr)
		})
	}
}

func TestBaseOnRemote(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		option string
		want   string
	}{
		{name: "no option", want: "develop"},
		{name: "option wins", option: "origin/release", want: "release"},
		{name: "option names another ref", option: "v1.0"},
		{name: "option names another remote", option: "upstream/main"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := baseOnRemote("origin", test.option, "develop"); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestBranchesToFetch(t *testing.T) {
	t.Parallel()

	info := git.RemoteInfo{DefaultBranch: "main", Branches: map[string]bool{"x": true, "develop": true}}

	tests := []struct {
		name         string
		base, branch string
		want         []string
	}{
		{name: "base and branch", base: "develop", branch: "x", want: []string{"develop", "x"}},
		{name: "default branch", base: "main", branch: "new", want: []string{"main"}},
		{name: "branch is the base", base: "develop", branch: "develop", want: []string{"develop"}},
		{name: "base is missing", base: "gone", branch: "x", want: []string{"x"}},
		{name: "base is not a branch", branch: "new"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := branchesToFetch(info, test.base, test.branch); !slices.Equal(got, test.want) {
				t.Errorf("got %v, want %v", got, test.want)
			}
		})
	}
}

// wantError fails the test when err does not contain want, or when want is
// empty and err is not nil.
func wantError(t *testing.T, err error, want string) {
	t.Helper()

	switch {
	case want == "" && err != nil:
		t.Errorf("unexpected error: %v", err)
	case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
		t.Errorf("got error %v, want it to contain %q", err, want)
	}
}

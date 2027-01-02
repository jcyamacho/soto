package workspace

import (
	"slices"
	"testing"

	"github.com/jcyamacho/soto/internal/git"
)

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

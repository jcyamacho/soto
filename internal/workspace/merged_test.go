package workspace

import "testing"

func TestIsFinished(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		branches []branchWork
		want     bool
	}{
		{name: "merged", branches: []branchWork{workMerged}, want: true},
		{name: "new", branches: []branchWork{workNone}},
		{name: "unmerged", branches: []branchWork{workUnmerged}},
		{name: "all merged", branches: []branchWork{workMerged, workMerged}, want: true},
		{name: "merged and not needed", branches: []branchWork{workNone, workMerged}, want: true},
		{name: "all new", branches: []branchWork{workNone, workNone}},
		{name: "merged and unmerged", branches: []branchWork{workMerged, workUnmerged}},
		{name: "no repository"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := isFinished(test.branches); got != test.want {
				t.Errorf("got %t, want %t", got, test.want)
			}
		})
	}
}

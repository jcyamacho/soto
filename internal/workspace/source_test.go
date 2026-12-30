package workspace

import "testing"

func TestChooseBase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		configured string
		remote     remoteState
		current    string
		want       baseBranch
	}{
		{
			name:    "default branch of the remote",
			remote:  remoteState{name: "origin", defaultBranch: "main"},
			current: "topic",
			want:    baseBranch{name: "main", remote: "origin"},
		},
		{
			name:       "key base wins",
			configured: "develop",
			remote:     remoteState{name: "origin", defaultBranch: "main"},
			current:    "topic",
			want:       baseBranch{name: "develop", remote: "origin"},
		},
		{
			name:    "nothing names the default branch",
			remote:  remoteState{name: "origin"},
			current: "topic",
			want:    baseBranch{remote: "origin"},
		},
		{
			name:    "remote without branches",
			remote:  remoteState{name: "origin", empty: true},
			current: "topic",
			want:    baseBranch{name: "topic"},
		},
		{
			name:    "no remote",
			current: "topic",
			want:    baseBranch{name: "topic"},
		},
		{
			name:       "no remote with key base",
			configured: "develop",
			current:    "topic",
			want:       baseBranch{name: "develop"},
		},
		{name: "no remote and detached HEAD"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := chooseBase(test.configured, test.remote, test.current); got != test.want {
				t.Errorf("got %+v, want %+v", got, test.want)
			}
		})
	}
}

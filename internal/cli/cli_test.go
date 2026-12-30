package cli_test

import "testing"

func TestInvalidCommandLineExitsWithCode2(t *testing.T) {
	w := newWorld(t)

	for _, args := range [][]string{
		{"create"},
		{"create", "--unknown", "x"},
		{"remove"},
		{"remove", "--keep-branches", "--delete-branches", "x"},
		{"list", "extra"},
		{"unknown"},
		{"project", "unknown"},
		{"shell", "init", "powershell"},
	} {
		res := w.run(w.home, args...)
		if res.code != 2 {
			t.Errorf("soto %v: exit code %d, want 2\n%s", args, res.code, res.stderr)
		}
	}
}

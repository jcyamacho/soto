package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// runTests isolates the git program from the configuration of the user.
func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "soto-git-test")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()

	config := filepath.Join(dir, "gitconfig")
	content := "[user]\n\tname = Test\n\temail = test@example.com\n[init]\n\tdefaultBranch = main\n"

	if err := os.WriteFile(config, []byte(content), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	for key, value := range map[string]string{"GIT_CONFIG_GLOBAL": config, "GIT_CONFIG_NOSYSTEM": "1"} {
		if err := os.Setenv(key, value); err != nil {
			fmt.Fprintln(os.Stderr, err)

			return 1
		}
	}

	return m.Run()
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// newClone returns a clone of a remote that has the branches main and topic.
func newClone(t *testing.T) Repo {
	t.Helper()

	home := t.TempDir()
	remote := filepath.Join(home, "remote")
	clone := filepath.Join(home, "clone")

	runGit(t, home, "init", "--quiet", remote)
	writeFile(t, filepath.Join(remote, "file.txt"), "content\n", 0o644)
	runGit(t, remote, "add", "--all")
	runGit(t, remote, "commit", "--quiet", "--message", "first")
	runGit(t, remote, "branch", "topic")
	runGit(t, home, "clone", "--quiet", remote, clone)

	return Repo{Dir: clone}
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

// replaceGit puts a git program in PATH that runs action when its arguments
// start with prefix, and then the real git program. action is shell code in
// which "$git" is the real program and "$state" an empty directory. The
// function returns that directory.
func replaceGit(t *testing.T, prefix, action string) string {
	t.Helper()

	program, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}

	dir, state := t.TempDir(), t.TempDir()
	script := fmt.Sprintf(`#!/bin/sh
git='%s'
state='%s'
case "$*" in
'%s'*) %s ;;
esac
exec "$git" "$@"
`, program, state, prefix, action)

	writeFile(t, filepath.Join(dir, "git"), script, 0o755)
	t.Setenv("PATH", dir+string(filepath.ListSeparator)+os.Getenv("PATH"))

	return state
}

func TestRetriesCommandThatCollides(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		run    func(ctx context.Context, repo Repo, dir string) error
	}{
		{"fetch", "fetch", func(ctx context.Context, repo Repo, _ string) error {
			return repo.Fetch(ctx, "origin", "topic")
		}},
		{"upstream", "branch --quiet --set-upstream-to", func(ctx context.Context, repo Repo, dir string) error {
			return repo.AddTrackingWorktree(ctx, dir, "topic", "origin")
		}},
		{"tracking worktree", "worktree add", func(ctx context.Context, repo Repo, dir string) error {
			return repo.AddTrackingWorktree(ctx, dir, "topic", "origin")
		}},
		{"new worktree", "worktree add", func(ctx context.Context, repo Repo, dir string) error {
			return repo.AddNewBranchWorktree(ctx, dir, "new", "main")
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := newClone(t)

			// The first attempt fails, as git does when it collides with another
			// process.
			state := replaceGit(t, test.prefix, `if mkdir "$state/failed" 2>/dev/null; then exit 128; fi`)

			if err := test.run(t.Context(), repo, filepath.Join(t.TempDir(), "worktree")); err != nil {
				t.Fatal(err)
			}

			if _, err := os.Stat(filepath.Join(state, "failed")); err != nil {
				t.Errorf("no attempt failed: %v", err)
			}
		})
	}
}

func TestReportsCommandThatKeepsFailing(t *testing.T) {
	t.Parallel()

	repo := newClone(t)

	err := repo.AddWorktree(t.Context(), filepath.Join(t.TempDir(), "worktree"), "missing")

	if gitErr, ok := errors.AsType[*Error](err); !ok || !strings.Contains(gitErr.Stderr, "missing") {
		t.Errorf("got error %v", err)
	}
}

func TestAddWorktreeReportsFailedHook(t *testing.T) {
	t.Parallel()

	repo := newClone(t)
	hook := "#!/bin/sh\necho 'the hook failed' >&2\nexit 2\n"
	writeFile(t, filepath.Join(repo.Dir, ".git", "hooks", "post-checkout"), hook, 0o755)

	err := repo.AddNewBranchWorktree(t.Context(), filepath.Join(t.TempDir(), "worktree"), "new", "main")

	if gitErr, ok := errors.AsType[*Error](err); !ok || !strings.Contains(gitErr.Stderr, "the hook failed") {
		t.Errorf("got error %v, want the message of the hook", err)
	}
}

func TestGitGetsEnvironmentOfRepo(t *testing.T) {
	t.Parallel()

	repo := newClone(t)
	repo.Environ = append(os.Environ(), "GIT_DIR="+filepath.Join(t.TempDir(), "missing"))

	if _, err := repo.Worktrees(t.Context()); !errors.Is(err, ErrNotRepository) {
		t.Errorf("got error %v, want %v", err, ErrNotRepository)
	}
}

func TestInterruptedWorktreeIsDiscarded(t *testing.T) {
	repo := newClone(t)
	dir := filepath.Join(t.TempDir(), "worktree")

	// git is stopped after it registered the worktree, and cleans up nothing.
	state := replaceGit(t, "worktree add", `"$git" "$@"; touch "$state/ready"; exec sleep 10`)
	ready := filepath.Join(state, "ready")

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- repo.AddNewBranchWorktree(ctx, dir, "new", "main") }()

	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}

		if time.Now().After(deadline) {
			t.Fatal("git did not add the worktree")
		}

		time.Sleep(10 * time.Millisecond)
	}

	cancel()

	if err := <-done; err == nil {
		t.Error("got no error for an interrupted worktree")
	}

	worktrees, err := repo.Worktrees(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if len(worktrees) != 1 {
		t.Errorf("Git still lists the worktree: %+v", worktrees)
	}

	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the directory still exists: %v", err)
	}
}

func TestErrNotRepository(t *testing.T) {
	plain := t.TempDir()

	if _, err := (Repo{Dir: plain}).CommonDir(t.Context()); !errors.Is(err, ErrNotRepository) {
		t.Errorf("CommonDir: got error %v, want %v", err, ErrNotRepository)
	}

	if _, err := (Repo{Dir: plain}).Worktrees(t.Context()); !errors.Is(err, ErrNotRepository) {
		t.Errorf("Worktrees: got error %v, want %v", err, ErrNotRepository)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := (Repo{Dir: plain}).CommonDir(canceled); err == nil || errors.Is(err, ErrNotRepository) {
		t.Errorf("canceled: got error %v", err)
	}

	t.Setenv("PATH", t.TempDir())

	if _, err := (Repo{Dir: plain}).CommonDir(t.Context()); err == nil || errors.Is(err, ErrNotRepository) {
		t.Errorf("without git: got error %v", err)
	}
}

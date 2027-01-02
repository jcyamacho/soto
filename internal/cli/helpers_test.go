package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jcyamacho/soto/internal/cli"
)

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// runTests isolates the git program from the configuration of the user.
func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "soto-test")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()

	gitConfig := filepath.Join(dir, "gitconfig")
	content := "[user]\n\tname = Test\n\temail = test@example.com\n[init]\n\tdefaultBranch = main\n"

	if err := os.WriteFile(gitConfig, []byte(content), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	for key, value := range map[string]string{"GIT_CONFIG_GLOBAL": gitConfig, "GIT_CONFIG_NOSYSTEM": "1"} {
		if err := os.Setenv(key, value); err != nil {
			fmt.Fprintln(os.Stderr, err)

			return 1
		}
	}

	return m.Run()
}

// world is a home directory with its own config directory, workspace root,
// repositories, and remotes.
type world struct {
	t    *testing.T
	home string
	// root is the workspace root.
	root string
	// config is the config directory.
	config string
	env    map[string]string
	pick   func(ctx context.Context, labels []string) (int, error)

	stdoutIsTerminal bool
	stderrIsTerminal bool
}

// waitForTerm is a shell script that creates the file ready, waits, and
// creates the file stopped when it receives SIGTERM.
const waitForTerm = `trap 'touch stopped; exit 0' TERM; touch ready; while :; do sleep 0.05; done`

type result struct {
	stdout string
	stderr string
	code   int
}

func newWorld(t *testing.T) *world {
	t.Helper()
	t.Parallel()

	return newSerialWorld(t)
}

// newSerialWorld is newWorld for a test that changes the environment of the
// test process, which a parallel test cannot do.
func newSerialWorld(t *testing.T) *world {
	t.Helper()

	home := t.TempDir()

	return &world{
		t:      t,
		home:   home,
		root:   filepath.Join(home, "soto"),
		config: filepath.Join(home, ".config", "soto"),
		env:    map[string]string{"TERM": "xterm-256color"},
	}
}

// run runs soto with dir as the current directory.
func (w *world) run(dir string, args ...string) result {
	w.t.Helper()

	return w.runContext(w.t.Context(), dir, args...)
}

// runContext runs soto like run, until ctx is canceled.
func (w *world) runContext(ctx context.Context, dir string, args ...string) result {
	w.t.Helper()

	var stdout, stderr bytes.Buffer

	// The settings of the user must not reach soto.
	environ := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")

		return strings.HasPrefix(name, "SOTO_") || slices.Contains([]string{"XDG_CONFIG_HOME", "VISUAL", "EDITOR", "NO_COLOR", "TERM"}, name)
	})

	for key, value := range w.env {
		environ = append(environ, key+"="+value)
	}

	code := cli.Run(ctx, cli.Env{
		Args:             args,
		Stdin:            strings.NewReader(""),
		Stdout:           &stdout,
		Stderr:           &stderr,
		StdoutIsTerminal: w.stdoutIsTerminal,
		StderrIsTerminal: w.stderrIsTerminal,
		Environ:          environ,
		Dir:              dir,
		Home:             w.home,
		Pick:             w.pick,
	})

	return result{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

// createInParallel runs soto create for the branches parallel-0, parallel-1,
// and so on at the same time, and returns the results in that order.
func (w *world) createInParallel(dir string, count int) []result {
	w.t.Helper()

	results := make([]result, count)
	var wg sync.WaitGroup

	for i := range count {
		wg.Go(func() { results[i] = w.run(dir, "create", fmt.Sprintf("parallel-%d", i)) })
	}

	wg.Wait()

	return results
}

// ok runs soto and fails the test when the exit code is not 0.
func (w *world) ok(dir string, args ...string) result {
	w.t.Helper()

	res := w.run(dir, args...)
	if res.code != 0 {
		w.t.Fatalf("soto %v: exit code %d\n%s", args, res.code, res.stderr)
	}

	return res
}

// fails runs soto and fails the test when the exit code is not code.
func (w *world) fails(code int, dir string, args ...string) result {
	w.t.Helper()

	res := w.run(dir, args...)
	if res.code != code {
		w.t.Fatalf("soto %v: exit code %d, want %d\nstdout: %s\nstderr: %s", args, res.code, code, res.stdout, res.stderr)
	}

	return res
}

// remote creates a bare repository with one commit on main.
func (w *world) remote(name string) string {
	w.t.Helper()

	dir := filepath.Join(w.home, "remotes", name+".git")
	git(w.t, w.home, "init", "--quiet", "--bare", dir)
	w.push(dir, "main", "README.md")

	return dir
}

// goOffline makes every remote unreachable.
func (w *world) goOffline() {
	w.t.Helper()

	if err := os.RemoveAll(filepath.Join(w.home, "remotes")); err != nil {
		w.t.Fatal(err)
	}
}

// push adds a commit that creates file to a branch of a remote. A new branch
// starts from main.
func (w *world) push(remote, branch, file string) {
	w.t.Helper()

	clone := filepath.Join(w.t.TempDir(), "clone")
	git(w.t, w.home, "clone", "--quiet", remote, clone)

	switch {
	case git(w.t, clone, "symbolic-ref", "--short", "HEAD") == branch:
	case gitSucceeds(clone, "rev-parse", "--verify", "--quiet", "origin/"+branch):
		git(w.t, clone, "switch", "--quiet", branch)
	default:
		git(w.t, clone, "switch", "--quiet", "--create", branch)
	}

	commitFile(w.t, clone, file)
	git(w.t, clone, "push", "--quiet", "origin", branch)
}

// repo creates a remote and a clone of it at ~/code/<name>.
func (w *world) repo(name string) string {
	w.t.Helper()

	return w.clone(w.remote(name), filepath.Join("code", name))
}

// localRepo creates a repository at ~/code/<name> that has no remote and one
// commit on main.
func (w *world) localRepo(name string) string {
	w.t.Helper()

	dir := filepath.Join(w.home, "code", name)
	git(w.t, w.home, "init", "--quiet", dir)
	commitFile(w.t, dir, "README.md")

	return dir
}

// setBase sets the key base of a registered repository project.
func (w *world) setBase(id, repo, base string) {
	w.t.Helper()

	content := fmt.Sprintf("path = %q\nbase = %q\n", repo, base)
	writeFile(w.t, filepath.Join(w.config, "projects", id, "project.toml"), content, 0o644)
}

// clone clones a remote to a path below the home directory.
func (w *world) clone(remote, path string, options ...string) string {
	w.t.Helper()

	dir := filepath.Join(w.home, path)
	args := append([]string{"clone", "--quiet"}, options...)
	git(w.t, w.home, append(args, remote, dir)...)

	return dir
}

// group registers the repositories and the group project checkout, which
// contains them.
func (w *world) group(repos ...string) {
	w.t.Helper()

	args := []string{"project", "add", "--id", "checkout"}
	for _, repo := range repos {
		w.ok(repo, "project", "add")
		args = append(args, "--member", filepath.Base(repo))
	}

	w.ok(w.home, args...)
}

// script writes the setup or the teardown script of a project.
func (w *world) script(project, name, body string) {
	w.t.Helper()

	writeFile(w.t, filepath.Join(w.config, "projects", project, name), "#!/bin/sh\n"+body+"\n", 0o755)
}

// breakRepository makes git refuse the repository at dir.
func breakRepository(t *testing.T, dir string) {
	t.Helper()

	if err := os.Rename(filepath.Join(dir, ".git"), filepath.Join(dir, "moved")); err != nil {
		t.Fatal(err)
	}
}

// breakWorktree makes git unable to read the changes of the worktree at dir.
func breakWorktree(t *testing.T, dir string) {
	t.Helper()

	index := git(t, dir, "rev-parse", "--path-format=absolute", "--git-path", "index")
	writeFile(t, index, "broken", 0o644)
}

// workspaces returns the path of the directory that holds the workspaces of a
// project.
func (w *world) workspaces(project string) string {
	return filepath.Join(w.root, project)
}

// workspace returns the path of a workspace directory or of a file in it.
// The branch has "-" in place of "/".
func (w *world) workspace(project, branch string, elem ...string) string {
	dir := filepath.Join(w.workspaces(project), project+"-"+branch)

	return filepath.Join(append([]string{dir}, elem...)...)
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}

	return strings.TrimSpace(string(out))
}

func gitSucceeds(dir string, args ...string) bool {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir

	return cmd.Run() == nil
}

func hasBranch(dir, branch string) bool {
	return gitSucceeds(dir, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
}

// commitFile creates a file in the worktree at dir and commits it.
func commitFile(t *testing.T, dir, name string) {
	t.Helper()

	writeFile(t, filepath.Join(dir, name), name+"\n", 0o644)
	git(t, dir, "add", "--all")
	git(t, dir, "commit", "--quiet", "--message", "add "+name)
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// interrupt runs soto, cancels it as a signal does once the file ready
// exists, and returns the result.
func (w *world) interrupt(ready, dir string, args ...string) result {
	w.t.Helper()

	ctx, cancel := context.WithCancel(w.t.Context())
	defer cancel()

	done := make(chan result, 1)
	go func() { done <- w.runContext(ctx, dir, args...) }()

	deadline := time.Now().Add(10 * time.Second)
	for !exists(ready) {
		if time.Now().After(deadline) {
			w.t.Fatalf("%s was not created", ready)
		}

		time.Sleep(10 * time.Millisecond)
	}

	cancel()

	return <-done
}

func exists(path string) bool {
	_, err := os.Lstat(path)

	return err == nil
}

func wantContains(t *testing.T, text, part string) {
	t.Helper()

	if !strings.Contains(text, part) {
		t.Errorf("got:\n%s\nwant it to contain: %s", text, part)
	}
}

func wantEqual[T comparable](t *testing.T, got, want T) {
	t.Helper()

	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

package cli_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jcyamacho/soto/internal/picker"
)

// addWorktree adds a worktree with Git outside the workspace root, as another tool
// does, and returns its path. The branch is new.
func (w *world) addWorktree(repo, branch string) string {
	w.t.Helper()

	dir := filepath.Join(w.home, "elsewhere", branch)
	git(w.t, repo, "worktree", "add", "--quiet", "-b", branch, dir)

	return dir
}

func TestWorktreeThatGitAddedIsWorkspace(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "project", "add")
	dir := w.addWorktree(api, "manual")

	table := strings.Join(strings.Fields(w.ok(w.home, "list").stdout), " ")
	wantEqual(t, table, "PROJECT BRANCH STATE PATH api manual clean "+dir)

	wantEqual(t, w.ok(api, "switch", "manual").stdout, dir+"\n")

	w.ok(w.home, "exec", "-p", "api", "manual", "--", "touch", "by-name")
	w.ok(dir, "exec", "--", "touch", "by-directory")
	wantEqual(t, exists(filepath.Join(dir, "by-name")), true)
	wantEqual(t, exists(filepath.Join(dir, "by-directory")), true)

	log := filepath.Join(w.home, "log")
	w.script("api", "setup", `echo "setup $SOTO_WORKTREE" >> `+log)
	w.script("api", "teardown", `echo "teardown $SOTO_WORKTREE" >> `+log)

	res := w.ok(api, "create", "--setup", "manual")
	wantContains(t, res.stderr, "api  exists   manual")
	wantEqual(t, res.stdout, dir+"\n")
	wantEqual(t, exists(w.workspace("api", "manual")), false)

	res = w.fails(1, api, "remove", "manual")
	wantContains(t, res.stderr, "has uncommitted changes or untracked files")
	wantEqual(t, exists(dir), true)

	res = w.ok(api, "remove", "--force", "manual")
	wantContains(t, res.stderr, "api  removed  manual, branch deleted")
	wantEqual(t, exists(dir), false)
	wantEqual(t, readFile(t, log), "setup "+dir+"\nteardown "+dir+"\n")
}

func TestListShowsOnlyWorktreesThatAreWorkspaces(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")
	git(t, api, "worktree", "add", "--quiet", "--detach", filepath.Join(w.home, "elsewhere", "detached"))

	const header = "PROJECT  BRANCH  STATE  PATH\n"
	wantEqual(t, w.ok(w.home, "list", "-p", "api").stdout, header)

	res := w.fails(1, w.home, "remove", "-p", "api", "--force", "main", "x")
	wantContains(t, res.stderr, `the workspace "main" of project "api" does not exist`)
	wantContains(t, res.stderr, `the workspace "x" of project "api" does not exist`)

	// A group project owns its workspaces also when another member is invalid.
	writeFile(t, filepath.Join(w.config, "projects", "web", "project.toml"), "", 0o644)
	w.fails(1, w.home, "list", "-p", "checkout")
	wantEqual(t, w.ok(w.home, "list", "-p", "api").stdout, header)
}

func TestProjectPathIsNeverWorkspace(t *testing.T) {
	w := newWorld(t)
	dir := w.addWorktree(w.repo("api"), "linked")
	writeFile(t, filepath.Join(w.config, "projects", "api", "project.toml"), fmt.Sprintf("path = %q\n", dir), 0o644)

	w.fails(1, w.home, "remove", "-p", "api", "--force", "linked")

	wantEqual(t, exists(dir), true)
}

func TestWorkspaceStaysVisibleAfterGitChangesIt(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	w.ok(api, "create", "y")

	git(t, w.workspace("api", "x"), "switch", "--quiet", "--create", "renamed")
	moved := filepath.Join(w.home, "moved")
	git(t, api, "worktree", "move", w.workspace("api", "y"), moved)

	wantEqual(t, w.ok(api, "switch", "renamed").stdout, w.workspace("api", "x")+"\n")
	wantEqual(t, w.ok(api, "switch", "y").stdout, moved+"\n")
	w.fails(1, api, "switch", "x")
}

func TestRemoveKeepsLockedWorktree(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "project", "add")
	dir := w.addWorktree(api, "busy")
	w.script("api", "teardown", "touch "+filepath.Join(w.home, "torn-down"))
	git(t, api, "worktree", "lock", "--reason", "agent at work", dir)

	for _, args := range [][]string{{"remove", "busy"}, {"remove", "--force", "busy"}} {
		res := w.fails(1, api, args...)
		wantContains(t, res.stderr, "soto: busy: the worktree "+dir+" is locked (agent at work); unlock it with: git -C "+api+" worktree unlock "+dir)
	}

	wantEqual(t, exists(dir), true)
	wantEqual(t, exists(filepath.Join(w.home, "torn-down")), false)

	git(t, api, "worktree", "unlock", dir)
	w.ok(api, "remove", "busy")
	wantEqual(t, exists(dir), false)
}

func TestRemoveKeepsWorkspaceThatContainsOtherWorktrees(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.group(api)
	w.ok(api, "create", "x")
	w.ok(w.home, "create", "-p", "checkout", "y")

	// Git does not report an ignored directory as a change.
	writeFile(t, filepath.Join(api, ".git", "info", "exclude"), "/nested/\n", 0o644)
	inWorktree := w.workspace("api", "x", "nested")
	git(t, api, "worktree", "add", "--quiet", "-b", "in-worktree", inWorktree)
	inGroup := w.workspace("checkout", "y", "nested")
	git(t, api, "worktree", "add", "--quiet", "-b", "in-group", inGroup)

	for _, args := range [][]string{{"remove", "x"}, {"remove", "--force", "x"}} {
		res := w.fails(1, api, args...)
		wantContains(t, res.stderr, "contains other worktrees: "+inWorktree+"; remove them first")
	}

	res := w.fails(1, w.home, "remove", "-p", "checkout", "--force", "y")
	wantContains(t, res.stderr, "contains other worktrees: "+inGroup+"; remove them first")

	// The command runs in the deepest workspace that contains the directory.
	w.ok(inWorktree, "exec", "--", "touch", "here")
	wantEqual(t, exists(filepath.Join(inWorktree, "here")), true)

	w.ok(api, "remove", "--force", "in-worktree", "in-group")
	w.ok(api, "remove", "x")
	w.ok(w.home, "remove", "-p", "checkout", "y")
}

func TestBranchInSeveralWorktreesIsAmbiguous(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	second := filepath.Join(w.home, "second")
	git(t, api, "worktree", "add", "--quiet", "--force", second, "x")

	wantEqual(t, strings.Count(w.ok(w.home, "list").stdout, "api      x       clean"), 2)

	for _, args := range [][]string{{"switch", "x"}, {"remove", "--force", "x"}, {"exec", "x", "--", "true"}, {"create", "x"}} {
		res := w.fails(1, api, args...)
		wantContains(t, res.stderr, `branch "x" is checked out in several worktrees: `)
		wantContains(t, res.stderr, second)
		wantContains(t, res.stderr, w.workspace("api", "x"))
	}

	wantEqual(t, exists(second), true)
}

func TestWorktreeWithDeletedDirectoryCanBeRemoved(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "project", "add")

	if err := os.RemoveAll(w.addWorktree(api, "gone")); err != nil {
		t.Fatal(err)
	}

	wantEqual(t, w.states("api")["gone"], "incomplete")

	res := w.fails(1, api, "switch", "gone")
	wantContains(t, res.stderr, "its directory is missing")
	wantEqual(t, res.stdout, "")

	w.pick = func(context.Context, []picker.Item, picker.DescribeFunc) (int, error) { return 0, nil }
	res = w.fails(1, api, "switch")
	wantContains(t, res.stderr, "its directory is missing")

	w.fails(1, api, "remove", "gone")
	w.ok(api, "remove", "--force", "gone")
	wantEqual(t, w.ok(api, "list").stdout, "PROJECT  BRANCH  STATE  PATH\n")
	wantEqual(t, hasBranch(api, "gone"), false)
}

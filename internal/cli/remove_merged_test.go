package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// states returns the state of each workspace in the output of list, by branch.
func (w *world) states(project string) map[string]string {
	w.t.Helper()

	states := map[string]string{}

	_, rows, _ := strings.Cut(strings.TrimSpace(w.ok(w.home, "list", "-p", project).stdout), "\n")
	for row := range strings.SplitSeq(rows, "\n") {
		fields := strings.Fields(row)
		states[fields[1]] = fields[2]
	}

	return states
}

// mergeOnRemote adds a commit to a branch of a workspace, pushes it, and merges
// it into main on the remote, as a Git host does. The repository of the
// workspace does not know about the merge.
func (w *world) mergeOnRemote(remote, dir, branch string) {
	w.t.Helper()

	commitFile(w.t, dir, branch+".txt")
	git(w.t, dir, "push", "--quiet", "origin", branch)

	clone := filepath.Join(w.t.TempDir(), "clone")
	git(w.t, w.home, "clone", "--quiet", remote, clone)
	git(w.t, clone, "merge", "--quiet", "--squash", "origin/"+branch)
	git(w.t, clone, "commit", "--quiet", "--message", "merge "+branch)
	git(w.t, clone, "push", "--quiet", "origin", "main")
}

func TestMergedWorkspacesAreListedAndRemovedTogether(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")

	want := map[string]string{
		"merge-commit":   "merged",
		"squash":         "merged",
		"rebase":         "merged",
		"new":            "clean",
		"fast-forward":   "clean",
		"continued":      "clean",
		"open":           "clean",
		"merged-changed": "dirty",
	}

	for branch := range want {
		w.ok(api, "create", branch)
	}

	for branch := range want {
		if branch != "new" {
			commitFile(t, w.workspace("api", branch), branch+".txt")
		}
	}

	git(t, api, "merge", "--quiet", "--ff-only", "fast-forward")

	for _, branch := range []string{"merge-commit", "continued", "merged-changed"} {
		git(t, api, "merge", "--quiet", "--no-ff", "--message", "merge "+branch, branch)
	}

	git(t, api, "merge", "--quiet", "--squash", "squash")
	git(t, api, "commit", "--quiet", "--message", "squash")
	git(t, api, "cherry-pick", "rebase")
	git(t, api, "push", "--quiet", "origin", "main")

	commitFile(t, w.workspace("api", "continued"), "more.txt")
	writeFile(t, w.workspace("api", "merged-changed", "notes.txt"), "mine\n", 0o644)

	// This workspace starts from the base that has all of the merges.
	w.ok(api, "create", "new-after-merges")
	want["new-after-merges"] = "clean"

	got := w.states("api")
	wantEqual(t, len(got), len(want))

	for branch, state := range want {
		if got[branch] != state {
			t.Errorf("%s: got state %q, want %q", branch, got[branch], state)
		}
	}

	res := w.ok(api, "remove", "--merged")
	wantEqual(t, res.stdout, "")

	for branch, state := range want {
		merged := state == "merged"

		if exists(w.workspace("api", branch)) == merged || hasBranch(api, branch) == merged {
			t.Errorf("%s: the workspace or the branch is not as expected after the removal\n%s", branch, res.stderr)
		}
	}

	res = w.ok(api, "remove", "--merged")
	wantContains(t, res.stderr, `project "api" has no merged workspace`)
}

func TestRemoveMergedSeesMergeOnRemote(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api")
	w.ok(api, "create", "x")
	w.ok(api, "create", "new")
	w.mergeOnRemote(remote, w.workspace("api", "x"), "x")

	wantEqual(t, w.states("api")["x"], "clean")

	res := w.ok(api, "remove", "--merged")

	wantContains(t, res.stderr, "api  removed  x, branch deleted")
	wantEqual(t, exists(w.workspace("api", "x")), false)
	wantEqual(t, exists(w.workspace("api", "new")), true)
}

func TestRemoveMergedUsesConfiguredBase(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	w.push(remote, "release", "release.txt")
	api := w.clone(remote, "code/api")
	w.ok(api, "create", "x")
	w.setBase("api", api, "release")
	w.mergeOnRemote(remote, w.workspace("api", "x"), "x")

	w.ok(api, "remove", "--merged")
	wantEqual(t, exists(w.workspace("api", "x")), true)

	w.setBase("api", api, "main")
	w.ok(api, "remove", "--merged")
	wantEqual(t, exists(w.workspace("api", "x")), false)
}

func TestRemoveMergedWithoutConnectionUsesLocalState(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api")
	w.ok(api, "create", "known")
	w.ok(api, "create", "unknown")
	w.mergeOnRemote(remote, w.workspace("api", "known"), "known")
	git(t, api, "fetch", "--quiet")
	w.mergeOnRemote(remote, w.workspace("api", "unknown"), "unknown")
	w.goOffline()

	res := w.ok(api, "remove", "--merged")

	wantContains(t, res.stderr, `warning: api: cannot reach remote "origin"`)
	wantContains(t, res.stderr, "api  removed  known, branch deleted")
	wantEqual(t, exists(w.workspace("api", "unknown")), true)
}

func TestRemoveMergedWithoutRemote(t *testing.T) {
	w := newWorld(t)
	local := w.localRepo("local")
	w.ok(local, "create", "x")
	w.ok(local, "create", "new")
	commitFile(t, w.workspace("local", "x"), "x.txt")
	git(t, local, "merge", "--quiet", "--no-ff", "--message", "merge x", "x")

	w.ok(local, "remove", "--merged", "--keep-branches")

	wantEqual(t, exists(w.workspace("local", "x")), false)
	wantEqual(t, hasBranch(local, "x"), true)
	wantEqual(t, exists(w.workspace("local", "new")), true)
}

func TestRemoveMergedGroupWorkspaceNeedsEveryRepository(t *testing.T) {
	w := newWorld(t)
	apiRemote, webRemote := w.remote("api"), w.remote("web")
	w.group(w.clone(apiRemote, "code/api"), w.clone(webRemote, "code/web"))

	for _, branch := range []string{"one-repository", "half-merged", "new"} {
		w.ok(w.home, "create", "-p", "checkout", branch)
	}

	w.mergeOnRemote(apiRemote, w.workspace("checkout", "one-repository", "api"), "one-repository")
	w.mergeOnRemote(apiRemote, w.workspace("checkout", "half-merged", "api"), "half-merged")
	commitFile(t, w.workspace("checkout", "half-merged", "web"), "open.txt")

	res := w.ok(w.home, "remove", "-p", "checkout", "--merged")

	wantContains(t, res.stderr, "api  removed  one-repository, branch deleted")
	wantContains(t, res.stderr, "web  removed  one-repository, branch deleted")
	wantEqual(t, exists(w.workspace("checkout", "one-repository")), false)
	wantEqual(t, exists(w.workspace("checkout", "half-merged", "api")), true)
	wantEqual(t, exists(w.workspace("checkout", "new", "api")), true)
}

func TestRemoveMergedRemovesNothingWhenOneCheckFails(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	w.group(w.clone(remote, "code/api"))

	for _, branch := range []string{"x", "y"} {
		w.ok(w.home, "create", "-p", "checkout", branch)
		w.mergeOnRemote(remote, w.workspace("checkout", branch, "api"), branch)
	}

	res := w.fails(1, w.workspace("checkout", "x"), "remove", "--merged")
	wantContains(t, res.stderr, "soto: x: the current directory is inside the workspace")
	wantEqual(t, strings.Contains(res.stderr, "--force"), false)

	writeFile(t, w.workspace("checkout", "x", "notes.txt"), "mine\n", 0o644)

	res = w.fails(1, w.home, "remove", "-p", "checkout", "--merged")
	wantContains(t, res.stderr, "soto: x: "+w.workspace("checkout", "x")+" contains files that soto did not create (notes.txt)")
	wantContains(t, res.stderr, "soto: --merged does not accept --force")
	wantEqual(t, exists(w.workspace("checkout", "y", "api")), true)
}

func TestRemoveMergedLeavesCurrentWorkspaceWithShellIntegration(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api")

	for _, branch := range []string{"x", "y"} {
		w.ok(api, "create", branch)
		w.mergeOnRemote(remote, w.workspace("api", branch), branch)
	}

	cdFile := filepath.Join(t.TempDir(), "cd")
	w.env["SOTO_CD_FILE"] = cdFile

	w.ok(w.workspace("api", "x"), "remove", "--merged")

	wantEqual(t, exists(w.workspaces("api")), false)
	wantEqual(t, readFile(t, cdFile), api+"\n")
}

func TestRemoveMergedFailsWhenItCannotReadWorkspace(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api")
	w.ok(api, "create", "x")
	w.ok(api, "create", "broken")
	w.mergeOnRemote(remote, w.workspace("api", "x"), "x")
	breakWorktree(t, w.workspace("api", "broken"))

	res := w.fails(1, api, "remove", "--merged")

	wantContains(t, res.stderr, "soto: broken: cannot read the worktree ")
	wantEqual(t, exists(w.workspace("api", "x")), true)
}

func TestRemoveMergedRejectsBranchesAndForce(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")

	wantContains(t, w.fails(2, api, "remove", "--merged", "x").stderr, "it accepts no branch")
	wantContains(t, w.fails(2, api, "remove", "--merged", "--force").stderr, "[merged force]")
	w.fails(2, api, "remove")
	wantEqual(t, exists(w.workspace("api", "x")), true)
}

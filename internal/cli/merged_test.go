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

func TestListShowsMergedWorkspaces(t *testing.T) {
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

	res := w.ok(api, "remove", "merge-commit", "squash", "rebase")

	for branch, state := range want {
		merged := state == "merged"

		if exists(w.workspace("api", branch)) == merged || hasBranch(api, branch) == merged {
			t.Errorf("%s: the workspace or the branch is not as expected after the removal\n%s", branch, res.stderr)
		}
	}
}

func TestMergeOnRemoteCountsAfterFetch(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api")
	w.ok(api, "create", "x")
	w.mergeOnRemote(remote, w.workspace("api", "x"), "x")

	wantEqual(t, w.states("api")["x"], "clean")

	git(t, api, "fetch", "--quiet")
	wantEqual(t, w.states("api")["x"], "merged")
}

func TestListComparesWithConfiguredBase(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	w.push(remote, "release", "release.txt")
	api := w.clone(remote, "code/api")
	w.ok(api, "create", "x")
	w.mergeOnRemote(remote, w.workspace("api", "x"), "x")
	git(t, api, "fetch", "--quiet")

	w.setBase("api", api, "release")
	wantEqual(t, w.states("api")["x"], "clean")

	w.setBase("api", api, "main")
	wantEqual(t, w.states("api")["x"], "merged")
}

func TestListShowsMergedWorkspaceWithoutRemote(t *testing.T) {
	w := newWorld(t)
	local := w.localRepo("local")
	w.ok(local, "create", "x")
	w.ok(local, "create", "new")
	commitFile(t, w.workspace("local", "x"), "x.txt")
	git(t, local, "merge", "--quiet", "--no-ff", "--message", "merge x", "x")

	states := w.states("local")
	wantEqual(t, states["x"], "merged")
	wantEqual(t, states["new"], "clean")
}

func TestMergedGroupWorkspaceNeedsEveryRepository(t *testing.T) {
	w := newWorld(t)
	apiRemote, webRemote := w.remote("api"), w.remote("web")
	api := w.clone(apiRemote, "code/api")
	w.group(api, w.clone(webRemote, "code/web"))

	for _, branch := range []string{"one-repository", "half-merged", "new"} {
		w.ok(w.home, "create", "-p", "checkout", branch)
	}

	w.mergeOnRemote(apiRemote, w.workspace("checkout", "one-repository", "api"), "one-repository")
	w.mergeOnRemote(apiRemote, w.workspace("checkout", "half-merged", "api"), "half-merged")
	commitFile(t, w.workspace("checkout", "half-merged", "web"), "open.txt")
	git(t, api, "fetch", "--quiet")

	states := w.states("checkout")
	wantEqual(t, states["one-repository"], "merged")
	wantEqual(t, states["half-merged"], "clean")
	wantEqual(t, states["new"], "clean")
}

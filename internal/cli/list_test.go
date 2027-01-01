package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListShowsStateOfWorkspaces(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(api, "create", "clean")
	w.ok(api, "create", "feature/dirty")
	w.ok(w.home, "create", "-p", "checkout", "partial")
	writeFile(t, w.workspace("api", "feature-dirty", "new.txt"), "work\n", 0o644)
	git(t, web, "worktree", "remove", w.workspace("checkout", "partial", "web"))

	// A worktree whose directory has only the name of the branch is not a
	// workspace.
	git(t, api, "worktree", "add", "--quiet", "-b", "other", filepath.Join(w.workspaces("api"), "other"))

	// A directory that is not a worktree is not a workspace.
	writeFile(t, w.workspace("api", "notes", "todo.txt"), "todo\n", 0o644)

	res := w.ok(w.home, "list")

	var rows [][]string
	for line := range strings.SplitSeq(strings.TrimSpace(res.stdout), "\n") {
		rows = append(rows, strings.Fields(line))
	}

	want := [][]string{
		{"PROJECT", "BRANCH", "STATE", "PATH"},
		{"api", "clean", "clean", w.workspace("api", "clean")},
		{"api", "feature/dirty", "dirty", w.workspace("api", "feature-dirty")},
		{"checkout", "partial", "incomplete", w.workspace("checkout", "partial")},
	}

	wantEqual(t, len(rows), len(want))
	for i := range min(len(rows), len(want)) {
		wantEqual(t, strings.Join(rows[i], " "), strings.Join(want[i], " "))
	}

	res = w.ok(w.home, "list", "-p", "checkout")
	wantEqual(t, strings.Count(res.stdout, "\n"), 2)
}

func TestListShowsWorkspaceWithDeletedWorktreeDirectoryAsIncomplete(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")

	// Git still lists the worktree after its directory is deleted.
	if err := os.RemoveAll(w.workspace("checkout", "x", "web")); err != nil {
		t.Fatal(err)
	}

	res := w.ok(w.home, "list")

	wantContains(t, strings.Join(strings.Fields(res.stdout), " "), "checkout x incomplete")
}

func TestListShowsWorkspaceWithMemberOnAnotherBranchAsIncomplete(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)

	for _, member := range []string{"api", "web"} {
		w.ok(w.home, "create", "-p", "checkout", "without-"+member)
		git(t, w.workspace("checkout", "without-"+member, member), "switch", "--quiet", "--create", "moved-"+member)
	}

	res := w.ok(w.home, "list")

	table := strings.Join(strings.Fields(res.stdout), " ")
	wantContains(t, table, "checkout without-api incomplete")
	wantContains(t, table, "checkout without-web incomplete")
}

func TestListShowsOtherWorkspacesWhenGitCannotReadSome(t *testing.T) {
	w := newWorld(t)
	api, lib, web := w.repo("api"), w.repo("lib"), w.repo("web")
	for _, repo := range []string{api, lib, web} {
		w.ok(repo, "create", "x")
	}

	breakRepository(t, api)
	breakWorktree(t, w.workspace("web", "x"))

	res := w.fails(1, w.home, "list")

	table := strings.Join(strings.Fields(res.stdout), " ")
	wantContains(t, table, "lib x clean")
	wantContains(t, table, "web x unreadable")
	wantContains(t, res.stderr, `soto: project "api": cannot read the repository `+api+": ")
	wantContains(t, res.stderr, "soto: cannot read the worktree "+w.workspace("web", "x")+": ")
}

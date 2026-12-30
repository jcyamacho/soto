package cli_test

import (
	"os"
	"strings"
	"testing"
)

func TestListShowsStateOfWorkspaces(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group("checkout", api, web)
	w.ok(api, "create", "clean")
	w.ok(api, "create", "feature/dirty")
	w.ok(w.home, "create", "-p", "checkout", "partial")
	writeFile(t, w.workspace("api", "feature-dirty", "new.txt"), "work\n", 0o644)
	git(t, web, "worktree", "remove", w.workspace("checkout", "partial", "web"))

	// A directory that is not a worktree is not a workspace.
	writeFile(t, w.workspace("api", "notes", "todo.txt"), "todo\n", 0o644)

	res := w.ok(w.home, "list")

	var rows [][]string
	for _, line := range strings.Split(strings.TrimSpace(res.stdout), "\n") {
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
	w.group("checkout", api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")

	// Git still lists the worktree after its directory is deleted.
	if err := os.RemoveAll(w.workspace("checkout", "x", "web")); err != nil {
		t.Fatal(err)
	}

	res := w.ok(w.home, "list")

	wantContains(t, strings.Join(strings.Fields(res.stdout), " "), "checkout x incomplete")
}

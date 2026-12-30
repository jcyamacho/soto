package cli_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jcyamacho/soto/internal/cli"
)

func TestRemoveRefusesChangesAndForceDiscardsThem(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	dir := w.workspace("api", "x")
	writeFile(t, filepath.Join(dir, "untracked.txt"), "work\n", 0o644)

	res := w.fails(1, api, "remove", "x")
	wantContains(t, res.stderr, "uncommitted changes or untracked files")
	wantEqual(t, exists(dir), true)

	res = w.ok(api, "remove", "--force", "x")
	wantContains(t, res.stderr, "api  removed  x, branch deleted")
	wantEqual(t, exists(dir), false)
	wantEqual(t, hasBranch(api, "x"), false)

	// The directory of the project goes with its last workspace, and the
	// workspace root stays.
	wantEqual(t, exists(w.workspace("api")), false)
	wantEqual(t, exists(w.root), true)
}

func TestRemoveDeletesSquashedBranchAndKeepsUnmergedBranch(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "squashed")
	w.ok(api, "create", "unmerged")
	w.ok(api, "create", "discarded")
	commitFile(t, w.workspace("api", "squashed"), "squashed.txt")
	commitFile(t, w.workspace("api", "unmerged"), "unmerged.txt")
	commitFile(t, w.workspace("api", "discarded"), "discarded.txt")

	git(t, api, "merge", "--quiet", "--squash", "squashed")
	git(t, api, "commit", "--quiet", "--message", "squashed")
	git(t, api, "push", "--quiet", "origin", "main")

	res := w.ok(api, "remove", "squashed", "unmerged")
	wantContains(t, res.stderr, "api  removed  squashed, branch deleted")
	wantContains(t, res.stderr, "api  removed  unmerged, branch kept (unmerged)")
	wantEqual(t, hasBranch(api, "squashed"), false)
	wantEqual(t, hasBranch(api, "unmerged"), true)

	res = w.ok(api, "remove", "--delete-branches", "discarded")
	wantContains(t, res.stderr, "api  removed  discarded, branch deleted")
	wantEqual(t, hasBranch(api, "discarded"), false)
}

func TestRemoveDeletesPushedBranchAndKeepsBranchOnRequest(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "pushed")
	w.ok(api, "create", "kept")
	commitFile(t, w.workspace("api", "pushed"), "pushed.txt")
	git(t, w.workspace("api", "pushed"), "push", "--quiet", "--set-upstream", "origin", "pushed")

	res := w.ok(api, "remove", "pushed")
	wantContains(t, res.stderr, "api  removed  pushed, branch deleted")

	res = w.ok(api, "remove", "--keep-branches", "kept")
	wantContains(t, res.stderr, "api  removed  kept, branch kept")
	wantEqual(t, hasBranch(api, "kept"), true)
}

func TestRemoveWithoutRemoteComparesWithCurrentBranch(t *testing.T) {
	w := newWorld(t)
	local := w.localRepo("local")

	for _, branch := range []string{"unchanged", "merged", "squashed", "unmerged"} {
		w.ok(local, "create", branch)
	}

	for _, branch := range []string{"merged", "squashed", "unmerged"} {
		commitFile(t, w.workspace("local", branch), branch+".txt")
	}

	git(t, local, "merge", "--quiet", "merged")
	git(t, local, "merge", "--quiet", "--squash", "squashed")
	git(t, local, "commit", "--quiet", "--message", "squashed")

	res := w.ok(local, "remove", "unchanged", "merged", "squashed", "unmerged")

	wantContains(t, res.stderr, "local  removed  unchanged, branch deleted")
	wantContains(t, res.stderr, "local  removed  merged, branch deleted")
	wantContains(t, res.stderr, "local  removed  squashed, branch deleted")
	wantContains(t, res.stderr, "local  removed  unmerged, branch kept (unmerged)")
	wantEqual(t, hasBranch(local, "squashed"), false)
	wantEqual(t, hasBranch(local, "unmerged"), true)
}

func TestRemoveWithoutRemoteComparesWithConfiguredBase(t *testing.T) {
	w := newWorld(t)
	local := w.localRepo("local")
	w.ok(local, "create", "x")
	w.setBase("local", local, "main")
	commitFile(t, w.workspace("local", "x"), "x.txt")
	git(t, local, "switch", "--quiet", "--create", "other")
	git(t, local, "merge", "--quiet", "x")

	res := w.ok(local, "remove", "x")

	wantContains(t, res.stderr, "local  removed  x, branch kept (unmerged)")
	wantEqual(t, hasBranch(local, "x"), true)
}

func TestRemoveWithoutRemoteKeepsBranchWhenHeadIsDetached(t *testing.T) {
	w := newWorld(t)
	local := w.localRepo("local")
	w.ok(local, "create", "x")
	git(t, local, "switch", "--quiet", "--detach")

	res := w.ok(local, "remove", "x")

	wantContains(t, res.stderr, "local  removed  x, branch kept (unmerged)")
	wantEqual(t, hasBranch(local, "x"), true)
}

func TestRemoveChecksEveryWorkspaceBeforeItRemoves(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")

	res := w.fails(1, api, "remove", "x", "missing")
	wantContains(t, res.stderr, `the workspace "missing" of project "api" does not exist`)
	wantEqual(t, exists(w.workspace("api", "x")), true)

	res = w.fails(1, w.workspace("api", "x"), "remove", "--force", "x")
	wantContains(t, res.stderr, "the current directory is inside the workspace")
	wantEqual(t, exists(w.workspace("api", "x")), true)
}

func TestRemoveGroupWorkspace(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group("checkout", api, web)
	writeFile(t, filepath.Join(w.config, "projects", "checkout", "files", "AGENTS.md"), "notes\n", 0o644)
	w.ok(w.home, "create", "-p", "checkout", "x")
	dir := w.workspace("checkout", "x")
	writeFile(t, filepath.Join(dir, "notes.txt"), "mine\n", 0o644)

	res := w.fails(1, w.home, "remove", "-p", "checkout", "x")
	wantContains(t, res.stderr, "contains files that soto did not create (notes.txt)")
	wantEqual(t, exists(filepath.Join(dir, "api")), true)

	if err := os.Remove(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}

	res = w.ok(w.home, "remove", "-p", "checkout", "x")
	wantContains(t, res.stderr, "api  removed  x, branch deleted")
	wantContains(t, res.stderr, "web  removed  x, branch deleted")
	wantEqual(t, exists(w.workspace("checkout")), false)
	wantEqual(t, exists(filepath.Join(w.config, "projects", "checkout", "files", "AGENTS.md")), true)
}

func TestRemoveNeverDeletesBaseBranch(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	git(t, api, "switch", "--quiet", "--detach")
	w.ok(api, "create", "main")

	res := w.ok(api, "remove", "--delete-branches", "main")

	wantContains(t, res.stderr, "api  removed  main, branch kept (base branch)")
	wantEqual(t, hasBranch(api, "main"), true)
}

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

func TestSwitchWithBranch(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	cdFile := filepath.Join(t.TempDir(), "cd")
	w.env["SOTO_CD_FILE"] = cdFile

	res := w.ok(w.home, "switch", "-p", "api", "x")
	wantEqual(t, res.stdout, w.workspace("api", "x")+"\n")
	wantEqual(t, readFile(t, cdFile), w.workspace("api", "x")+"\n")

	res = w.fails(1, api, "switch", "missing")
	wantContains(t, res.stderr, "soto create -p api missing")
	wantEqual(t, res.stdout, "")
}

func TestSwitchPicker(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group("checkout", api, web)
	w.ok(api, "create", "x")
	w.ok(w.home, "create", "-p", "checkout", "y")

	// Without a terminal there is no picker, and the command line is invalid.
	res := w.fails(2, w.home, "switch")
	wantContains(t, res.stderr, "pass the branch")

	var shown []string
	choice := 1
	w.pick = func(_ context.Context, labels []string) (int, error) {
		shown = labels

		return choice, nil
	}

	res = w.ok(w.home, "switch")
	wantEqual(t, len(shown), 4)
	wantContains(t, shown[0], "~/soto/api/x")
	wantContains(t, shown[1], "~/soto/checkout/y")
	wantContains(t, shown[2], "~/code/api")
	wantContains(t, shown[3], "~/code/web")
	wantEqual(t, res.stdout, w.workspace("checkout", "y")+"\n")

	choice = 0
	res = w.ok(w.home, "switch", "-p", "web")
	wantEqual(t, len(shown), 1)
	wantEqual(t, res.stdout, web+"\n")

	w.pick = func(context.Context, []string) (int, error) { return 0, cli.ErrPickAborted }
	res = w.fails(1, w.home, "switch")
	wantEqual(t, res.stdout+res.stderr, "")
}

func TestProjectAddAndList(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.ok(api, "create", "x")

	// A linked worktree registers the main worktree of its repository.
	res := w.fails(1, w.workspace("api", "x"), "project", "add")
	wantContains(t, res.stderr, "already exists")

	w.ok(w.home, "project", "add", "--id", "site", web)
	w.ok(w.home, "project", "add", "--id", "checkout", "--member", "api", "--member", "site")
	wantEqual(t, readFile(t, filepath.Join(w.config, "projects", "checkout", "project.toml")), "members = [\"api\", \"site\"]\n")

	res = w.fails(1, w.home, "project", "add", "--id", "nested", "--member", "checkout")
	wantContains(t, res.stderr, "must be a repository project")
	w.fails(1, w.home, "project", "add", "--id", "ghost", "--member", "nobody")
	w.fails(2, w.home, "project", "add", "--member", "api")
	w.fails(1, w.home, "project", "add", w.home)

	writeFile(t, filepath.Join(w.config, "projects", "broken", "project.toml"), "path = \"relative\"\n", 0o644)
	if err := os.RemoveAll(web); err != nil {
		t.Fatal(err)
	}

	res = w.ok(w.home, "project", "list")
	wantContains(t, res.stdout, "api")
	wantContains(t, strings.Join(strings.Fields(res.stdout), " "), "broken - - invalid")
	wantContains(t, strings.Join(strings.Fields(res.stdout), " "), "checkout group api,site ok")
	wantContains(t, strings.Join(strings.Fields(res.stdout), " "), "site repository "+web+" missing")
	wantContains(t, res.stderr, "broken/project.toml: path: path \"relative\" must be absolute or start with ~")

	// A command that needs the invalid project names the file and the rule.
	res = w.fails(1, w.home, "list", "-p", "broken")
	wantContains(t, res.stderr, "broken/project.toml")
}

func TestProjectSetupCreatesScriptFromTemplate(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.group("checkout", api)
	w.env["EDITOR"] = "true"

	w.ok(api, "project", "setup")

	script := filepath.Join(w.config, "projects", "api", "setup")
	wantContains(t, readFile(t, script), "# Setup script for new worktrees of this project.")

	info, err := os.Stat(script)
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, info.Mode().Perm()&0o111 != 0, true)

	// An existing script stays as it is.
	writeFile(t, script, "#!/bin/sh\n", 0o755)
	w.ok(api, "project", "setup")
	wantEqual(t, readFile(t, script), "#!/bin/sh\n")

	res := w.fails(1, w.home, "project", "setup", "-p", "checkout")
	wantContains(t, res.stderr, "group project")
}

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

func TestShellInitPrintsFunctionAndCompletions(t *testing.T) {
	w := newWorld(t)

	for _, shell := range []string{"zsh", "bash", "fish"} {
		res := w.ok(w.home, "shell", "init", shell)
		wantContains(t, res.stdout, "SOTO_CD_FILE")
		wantContains(t, res.stdout, "__complete")
	}
}

func TestCompletions(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	git(t, api, "branch", "local-only")
	w.push(filepath.Join(w.home, "remotes", "api.git"), "remote-only", "remote.txt")
	git(t, api, "fetch", "--quiet")
	w.ok(api, "create", "with-workspace")

	complete := func(args ...string) []string {
		res := w.ok(api, append([]string{"__complete"}, args...)...)
		lines := strings.Split(strings.TrimSpace(res.stdout), "\n")

		// The last line is the completion directive.
		return lines[:len(lines)-1]
	}

	wantEqual(t, strings.Join(complete("create", ""), " "), "local-only main remote-only")
	wantEqual(t, strings.Join(complete("switch", ""), " "), "with-workspace")
	wantEqual(t, strings.Join(complete("remove", "with-workspace", ""), " "), "")
	wantEqual(t, strings.Join(complete("list", "-p", ""), " "), "api")
	wantEqual(t, strings.Join(complete("exec", ""), " "), "with-workspace")
	wantEqual(t, strings.Join(complete("exec", "with-workspace", "--", ""), " "), "")
}

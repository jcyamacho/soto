package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveRefusesChangesAndForceDiscardsThem(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	dir := w.workspace("api", "x")
	writeFile(t, filepath.Join(dir, "untracked.txt"), "work\n", 0o644)

	res := w.fails(1, api, "remove", "x")
	wantContains(t, res.stderr, "uncommitted changes or untracked files; commit them, stash them with git stash -u, or pass --force to discard them")
	wantEqual(t, exists(dir), true)

	res = w.ok(api, "remove", "--force", "x")
	wantContains(t, res.stderr, "api  removed  x, branch deleted")
	wantEqual(t, exists(dir), false)
	wantEqual(t, hasBranch(api, "x"), false)

	// The directory of the project goes with its last workspace, and the
	// workspace root stays.
	wantEqual(t, exists(w.workspaces("api")), false)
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
	wantContains(t, res.stderr, "the current directory is inside the workspace "+w.workspace("api", "x")+
		"; run: cd "+api+", and then the same command with -p api")
	wantEqual(t, exists(w.workspace("api", "x")), true)
}

func TestRemoveLeavesCurrentWorkspaceWithShellIntegration(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	cdFile := filepath.Join(t.TempDir(), "cd")
	w.env["SOTO_CD_FILE"] = cdFile
	current := w.workspace("api", "x", "docs")
	writeFile(t, filepath.Join(current, "untracked.txt"), "work\n", 0o644)

	res := w.fails(1, current, "remove", "x")
	wantContains(t, res.stderr, "uncommitted changes or untracked files")
	wantEqual(t, exists(current), true)
	wantEqual(t, exists(cdFile), false)

	res = w.ok(current, "remove", "--force", "x")
	wantEqual(t, res.stdout, "")
	wantEqual(t, exists(w.workspace("api", "x")), false)
	wantEqual(t, readFile(t, cdFile), api+"\n")
}

func TestRemoveLeavesCurrentGroupWorkspaceWithShellIntegration(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)

	for _, test := range []struct{ branch, current, want string }{
		{branch: "in-group", current: w.workspace("checkout", "in-group"), want: w.root},
		{branch: "in-member", current: w.workspace("checkout", "in-member", "web"), want: web},
	} {
		w.ok(w.home, "create", "-p", "checkout", test.branch)
		cdFile := filepath.Join(t.TempDir(), "cd")
		w.env["SOTO_CD_FILE"] = cdFile

		w.ok(test.current, "remove", test.branch)

		wantEqual(t, exists(w.workspace("checkout", test.branch)), false)
		wantEqual(t, readFile(t, cdFile), test.want+"\n")
		delete(w.env, "SOTO_CD_FILE")
	}
}

func TestRemoveLeavesOnlyDeletedDirectoryAfterFailure(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")
	w.ok(w.home, "create", "-p", "checkout", "y")
	w.script("api", "teardown", "exit 3")
	cdFile := filepath.Join(t.TempDir(), "cd")
	w.env["SOTO_CD_FILE"] = cdFile

	w.fails(1, w.workspace("checkout", "x", "api"), "remove", "x")
	wantEqual(t, exists(w.workspace("checkout", "x", "api")), true)
	wantEqual(t, exists(cdFile), false)

	w.fails(1, w.workspace("checkout", "y", "web"), "remove", "y")
	wantEqual(t, exists(w.workspace("checkout", "y", "web")), false)
	wantEqual(t, readFile(t, cdFile), web+"\n")
}

func TestRemoveDoesNotChangeDirectoryFromOutside(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	cdFile := filepath.Join(t.TempDir(), "cd")
	w.env["SOTO_CD_FILE"] = cdFile

	w.ok(api, "remove", "x")

	wantEqual(t, exists(cdFile), false)
}

func TestRemoveReportsRepositoryThatGitCannotReadWithOtherFailedChecks(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.group(api)
	w.ok(w.home, "create", "-p", "checkout", "x")

	breakRepository(t, api)

	res := w.fails(1, w.home, "remove", "-p", "checkout", "missing", "x")

	wantContains(t, res.stderr, `the workspace "missing" of project "checkout" does not exist`)
	wantContains(t, res.stderr, "soto: x: cannot read the repository "+api+": ")
	wantEqual(t, exists(w.workspace("checkout", "x", "api")), true)
}

func TestRemoveRequiresForceForWorktreeThatGitCannotRead(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	breakWorktree(t, w.workspace("api", "x"))

	res := w.fails(1, api, "remove", "x")
	wantContains(t, res.stderr, "soto: x: cannot read the worktree "+w.workspace("api", "x")+": ")
	wantContains(t, res.stderr, "; pass --force to remove it without this check")
	wantEqual(t, exists(w.workspace("api", "x")), true)

	w.ok(api, "remove", "--force", "x")
	wantEqual(t, exists(w.workspace("api", "x")), false)
}

func TestRemoveGroupWorkspace(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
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
	wantEqual(t, exists(w.workspaces("checkout")), false)
	wantEqual(t, exists(filepath.Join(w.config, "projects", "checkout", "files", "AGENTS.md")), true)
}

func TestRemoveForceDiscardsOtherFilesButNotLinkedFiles(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.group(api)
	linked := filepath.Join(w.config, "projects", "checkout", "files", "docs", "guide.md")
	writeFile(t, linked, "guide\n", 0o644)
	w.ok(w.home, "create", "-p", "checkout", "x")
	writeFile(t, w.workspace("checkout", "x", "notes.txt"), "mine\n", 0o644)

	w.ok(w.home, "remove", "-p", "checkout", "--force", "x")

	wantEqual(t, exists(w.workspace("checkout", "x")), false)
	wantEqual(t, readFile(t, linked), "guide\n")
}

func TestRemoveKeepsBranchesOfMemberOnAnotherBranch(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")
	moved := w.workspace("checkout", "x", "api")
	git(t, moved, "switch", "--quiet", "--create", "moved")

	res := w.fails(1, w.home, "remove", "-p", "checkout", "x")
	wantContains(t, res.stderr, `is on branch "moved"; pass --force to remove it`)
	wantEqual(t, exists(moved), true)

	res = w.ok(w.home, "remove", "-p", "checkout", "--force", "--delete-branches", "x")
	wantContains(t, res.stderr, `api  removed  worktree on branch "moved"`)
	wantContains(t, res.stderr, "web  removed  x, branch deleted")
	wantEqual(t, hasBranch(api, "moved"), true)
	wantEqual(t, hasBranch(api, "x"), true)
	wantEqual(t, hasBranch(web, "x"), false)
}

func TestRemoveContinuesAfterFailureAndSecondRunCompletes(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")
	locked := w.workspace("checkout", "x", "api")

	// The lock comes after the checks, so Git refuses the removal.
	w.script("web", "teardown", `git -C "$SOTO_WORKSPACE/api" worktree lock "$SOTO_WORKSPACE/api"`)

	res := w.fails(1, w.home, "remove", "-p", "checkout", "x")
	wantContains(t, res.stderr, "api  failed")
	wantContains(t, res.stderr, "web  removed  x, branch deleted")
	wantEqual(t, exists(locked), true)
	wantEqual(t, hasBranch(api, "x"), true)

	git(t, api, "worktree", "unlock", locked)

	res = w.ok(w.home, "remove", "-p", "checkout", "x")
	wantContains(t, res.stderr, "api  removed  x, branch deleted")
	wantEqual(t, exists(w.workspace("checkout", "x")), false)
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

func TestRemoveNeverDeletesDefaultBranchThatGitDidNotRecord(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	git(t, api, "remote", "set-head", "origin", "--delete")
	git(t, api, "switch", "--quiet", "--detach")
	w.ok(api, "create", "main")
	w.ok(api, "create", "unchanged")

	res := w.ok(api, "remove", "main", "unchanged")

	wantContains(t, res.stderr, "api  removed  main, branch kept (base branch)")
	wantContains(t, res.stderr, "api  removed  unchanged, branch deleted")
	wantEqual(t, hasBranch(api, "main"), true)
}

func TestRemoveNeverDeletesDefaultBranchThatChangedOnRemote(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api")
	w.push(remote, "trunk", "trunk.txt")
	git(t, remote, "symbolic-ref", "HEAD", "refs/heads/trunk")
	w.ok(api, "create", "trunk")

	res := w.ok(api, "remove", "--delete-branches", "trunk")

	wantContains(t, res.stderr, "api  removed  trunk, branch kept (base branch)")
	wantEqual(t, hasBranch(api, "trunk"), true)
}

func TestRemoveKeepsBranchWhenBaseIsUnknown(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	git(t, api, "remote", "set-head", "origin", "--delete")
	git(t, api, "switch", "--quiet", "--detach")
	w.ok(api, "create", "--no-fetch", "main")

	res := w.ok(api, "remove", "--delete-branches", "main")

	wantContains(t, res.stderr, "api  removed  main, branch kept (unknown base)")
	wantEqual(t, hasBranch(api, "main"), true)
}

func TestRemoveRefusesUntrackedFilesThatGitConfigHides(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	git(t, api, "config", "status.showUntrackedFiles", "no")
	w.ok(api, "create", "x")
	notes := w.workspace("api", "x", "notes.txt")
	writeFile(t, notes, "mine\n", 0o644)

	res := w.fails(1, api, "remove", "x")

	wantContains(t, res.stderr, "uncommitted changes or untracked files")
	wantEqual(t, exists(notes), true)
}

func TestRemoveKeepsUnpushedCommitsOfBranchWithUnrelatedHistory(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api")
	git(t, api, "switch", "--quiet", "--orphan", "pages")
	commitFile(t, api, "index.html")
	git(t, api, "switch", "--quiet", "main")
	w.ok(api, "create", "pages")

	res := w.ok(api, "remove", "pages")

	wantContains(t, res.stderr, "api  removed  pages, branch kept (unmerged)")
	wantEqual(t, hasBranch(api, "pages"), true)
}

func TestRemoveRefusesSubmodulesWithoutForce(t *testing.T) {
	w := newWorld(t)
	api, library := w.localRepo("api"), w.localRepo("library")
	git(t, api, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", library, "library")
	git(t, api, "commit", "--quiet", "--message", "add library")
	w.ok(api, "create", "x")
	git(t, w.workspace("api", "x"), "-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init")

	res := w.fails(1, api, "remove", "x")
	wantContains(t, res.stderr, "contains initialized submodules")
	wantEqual(t, exists(w.workspace("api", "x")), true)

	wantContains(t, w.ok(api, "remove", "--force", "x").stderr, "branch deleted")
}

func TestRemoveRequiresForceForDeletedWorktreeDirectory(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")

	if err := os.RemoveAll(w.workspace("checkout", "x", "web")); err != nil {
		t.Fatal(err)
	}

	res := w.fails(1, w.home, "remove", "-p", "checkout", "x")
	wantContains(t, res.stderr, "its directory is missing; pass --force to remove it")
	wantEqual(t, exists(w.workspace("checkout", "x", "api")), true)

	res = w.ok(w.home, "remove", "-p", "checkout", "--force", "x")
	wantContains(t, res.stderr, "api  removed  x, branch deleted")
	wantContains(t, res.stderr, "web  removed  x, branch deleted")
	wantEqual(t, exists(w.workspace("checkout", "x")), false)
	wantEqual(t, hasBranch(web, "x"), false)
}

func TestRemoveRunsTeardownScriptsBeforeItDeletesWorktrees(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")

	dir := w.workspace("checkout", "x")
	log := filepath.Join(w.home, "teardown.log")
	script := "#!/bin/sh\n" +
		"test -d \"$SOTO_WORKSPACE/api\" && test -d \"$SOTO_WORKSPACE/web\" || exit 1\n" +
		"echo \"$SOTO_PROJECT|$SOTO_BRANCH|$SOTO_SOURCE|$SOTO_WORKTREE|$SOTO_WORKSPACE|$PWD\" >> '" + log + "'\n" +
		"echo from-script\n"

	for _, id := range []string{"api", "web"} {
		writeFile(t, filepath.Join(w.config, "projects", id, "teardown"), script, 0o755)
	}

	untracked := filepath.Join(dir, "api", "untracked.txt")
	writeFile(t, untracked, "work\n", 0o644)
	w.fails(1, w.home, "remove", "-p", "checkout", "x")
	wantEqual(t, exists(log), false)

	if err := os.Remove(untracked); err != nil {
		t.Fatal(err)
	}

	res := w.ok(w.home, "remove", "-p", "checkout", "x")

	wantEqual(t, res.stdout, "")
	wantContains(t, res.stderr, "from-script")
	wantEqual(t, exists(dir), false)

	// The scripts run in the opposite order of the setup scripts.
	want := strings.Join([]string{"web", "x", web, filepath.Join(dir, "web"), dir, filepath.Join(dir, "web")}, "|") + "\n" +
		strings.Join([]string{"api", "x", api, filepath.Join(dir, "api"), dir, filepath.Join(dir, "api")}, "|") + "\n"
	wantEqual(t, readFile(t, log), want)
}

func TestRemoveKeepsWorktreeWhenTeardownFailsAndSecondRunCompletes(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")

	docker := filepath.Join(w.home, "docker")
	writeFile(t, filepath.Join(w.config, "projects", "api", "teardown"), "#!/bin/sh\ntest -e '"+docker+"'\n", 0o755)

	res := w.fails(1, w.home, "remove", "-p", "checkout", "x")

	wantContains(t, res.stderr, "api  teardown-failed  ")
	wantContains(t, res.stderr, "; pass --no-teardown to remove without teardown scripts")
	wantContains(t, res.stderr, "web  removed  x, branch deleted")
	wantEqual(t, exists(w.workspace("checkout", "x", "api")), true)
	wantEqual(t, hasBranch(api, "x"), true)

	writeFile(t, docker, "", 0o644)

	res = w.ok(w.home, "remove", "-p", "checkout", "x")
	wantContains(t, res.stderr, "api  removed  x, branch deleted")
	wantEqual(t, exists(w.workspace("checkout", "x")), false)
}

func TestRemoveSkipsTeardownOnlyOnRequest(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	script := filepath.Join(w.config, "projects", "api", "teardown")
	writeFile(t, script, "#!/bin/sh\nexit 3\n", 0o644)

	res := w.fails(1, api, "remove", "x")
	wantContains(t, res.stderr, "is not executable")
	wantEqual(t, exists(w.workspace("api", "x")), true)

	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}

	res = w.fails(1, api, "remove", "--force", "x")
	wantContains(t, res.stderr, "exit status 3")
	wantEqual(t, exists(w.workspace("api", "x")), true)

	w.ok(api, "remove", "--no-teardown", "x")
	wantEqual(t, exists(w.workspace("api", "x")), false)
}

func TestRemoveForceSkipsTeardownOfDeletedWorktreeDirectory(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")
	writeFile(t, filepath.Join(w.config, "projects", "web", "teardown"), "#!/bin/sh\nexit 3\n", 0o755)

	if err := os.RemoveAll(w.workspace("checkout", "x", "web")); err != nil {
		t.Fatal(err)
	}

	res := w.ok(w.home, "remove", "-p", "checkout", "--force", "x")
	wantContains(t, res.stderr, "web  removed  x, branch deleted")
}

func TestRemoveKeepsFilesThatTeardownCreates(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	writeFile(t, filepath.Join(w.config, "projects", "api", "teardown"), "#!/bin/sh\necho data > backup.sql\n", 0o755)

	// With this setting, Git alone would delete the file with the worktree.
	git(t, api, "config", "status.showUntrackedFiles", "no")

	res := w.fails(1, api, "remove", "x")

	wantContains(t, res.stderr, "api  failed   git worktree: ")
	wantContains(t, res.stderr, "contains modified or untracked files")
	wantEqual(t, readFile(t, w.workspace("api", "x", "backup.sql")), "data\n")
}

func TestRemoveKeepsWorktreeWhenTeardownIsInterrupted(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	writeFile(t, filepath.Join(w.config, "projects", "api", "teardown"), "#!/bin/sh\n"+waitForTerm+"\n", 0o755)
	dir := w.workspace("api", "x")

	res := w.interrupt(filepath.Join(dir, "ready"), api, "remove", "x")

	wantEqual(t, res.code, 1)
	wantEqual(t, exists(filepath.Join(dir, "stopped")), true)
}

func TestRemoveRunsGroupTeardownScriptBeforeTheMembers(t *testing.T) {
	w := newWorld(t)
	w.group(w.repo("api"), w.repo("web"))
	w.ok(w.home, "create", "-p", "checkout", "x")

	dir := w.workspace("checkout", "x")
	log := filepath.Join(w.home, "teardown.log")

	for _, id := range []string{"api", "web"} {
		w.script(id, "teardown", "echo $SOTO_PROJECT >> '"+log+"'")
	}

	w.script("checkout", "teardown", "test -d api && test -d web || exit 1\n"+
		"echo \"$SOTO_PROJECT|$SOTO_BRANCH|$SOTO_WORKSPACE|$PWD|${SOTO_SOURCE-unset}|${SOTO_WORKTREE-unset}\" >> '"+log+"'")

	untracked := filepath.Join(dir, "api", "untracked.txt")
	writeFile(t, untracked, "work\n", 0o644)
	w.fails(1, w.home, "remove", "-p", "checkout", "x")
	wantEqual(t, exists(log), false)

	if err := os.Remove(untracked); err != nil {
		t.Fatal(err)
	}

	res := w.ok(w.home, "remove", "-p", "checkout", "x")

	wantEqual(t, res.stdout, "")
	wantEqual(t, exists(dir), false)

	want := strings.Join([]string{"checkout", "x", dir, dir, "unset", "unset"}, "|") + "\nweb\napi\n"
	wantEqual(t, readFile(t, log), want)
}

func TestRemoveKeepsGroupWorkspaceWhenItsTeardownFails(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")
	w.ok(w.home, "create", "-p", "checkout", "y")

	log := filepath.Join(w.home, "teardown.log")
	w.script("api", "teardown", "echo $SOTO_BRANCH >> '"+log+"'")
	w.script("checkout", "teardown", "test $SOTO_BRANCH != x")

	res := w.fails(1, w.home, "remove", "-p", "checkout", "x", "y")

	wantContains(t, res.stderr, "checkout  teardown-failed  ")
	wantContains(t, res.stderr, "; pass --no-teardown to remove without teardown scripts")

	for _, repo := range []string{api, web} {
		wantEqual(t, exists(w.workspace("checkout", "x", filepath.Base(repo))), true)
		wantEqual(t, hasBranch(repo, "x"), true)
	}

	// The failure in one workspace does not keep the other one.
	wantEqual(t, exists(w.workspace("checkout", "y")), false)
	wantEqual(t, readFile(t, log), "y\n")

	w.fails(1, w.home, "remove", "-p", "checkout", "--force", "x")
	wantEqual(t, exists(w.workspace("checkout", "x", "api")), true)

	w.ok(w.home, "remove", "-p", "checkout", "--no-teardown", "x")
	wantEqual(t, exists(w.workspace("checkout", "x")), false)
	wantEqual(t, readFile(t, log), "y\n")
}

func TestRemoveRunsGroupTeardownAgainWhenMembersAreGone(t *testing.T) {
	w := newWorld(t)
	w.group(w.repo("api"), w.repo("web"))
	w.ok(w.home, "create", "-p", "checkout", "x")

	log := filepath.Join(w.home, "teardown.log")
	w.script("checkout", "teardown", "ls >> '"+log+"'")
	w.script("web", "teardown", "exit 3")
	w.fails(1, w.home, "remove", "-p", "checkout", "x")

	w.script("web", "teardown", "exit 0")
	w.ok(w.home, "remove", "-p", "checkout", "x")

	wantEqual(t, readFile(t, log), "api\nweb\nweb\n")
	wantEqual(t, exists(w.workspace("checkout", "x")), false)
}

func TestRemoveRefusesFilesThatGroupSetupCreates(t *testing.T) {
	w := newWorld(t)
	w.group(w.repo("api"))
	w.script("checkout", "setup", "echo data > generated.env")
	w.ok(w.home, "create", "-p", "checkout", "x")

	res := w.fails(1, w.home, "remove", "-p", "checkout", "x")
	wantContains(t, res.stderr, "contains files that soto did not create (generated.env)")

	w.ok(w.home, "remove", "-p", "checkout", "--force", "x")
}

func TestRemoveRecognizesCurrentWorkspaceWhenPathHasOtherCase(t *testing.T) {
	w := newWorld(t)
	w.group(w.repo("api"))
	w.ok(w.home, "create", "-p", "checkout", "x")

	current := filepath.Join(w.home, strings.ToUpper(filepath.Base(w.root)), "checkout", "checkout-x", "api")
	if !exists(current) {
		t.Skip("the file system distinguishes upper case from lower case")
	}

	res := w.fails(1, current, "remove", "x")
	wantContains(t, res.stderr, "the current directory is inside the workspace "+w.workspace("checkout", "x"))
	wantEqual(t, exists(w.workspace("checkout", "x")), true)
}

func TestRemoveKeepsLinkedDirectoryOfWorkspaces(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	disk := filepath.Join(w.home, "disk")

	for _, dir := range []string{disk, w.root} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(disk, w.workspaces("api")); err != nil {
		t.Fatal(err)
	}

	w.ok(api, "create", "one")
	w.ok(api, "create", "two")
	w.ok(api, "remove", "one")

	wantContains(t, w.ok(api, "list").stdout, w.workspace("api", "two"))
}

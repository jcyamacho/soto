package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecRunsCommandInEveryMemberAndContinuesAfterFailure(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group("checkout", api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")

	cdFile := filepath.Join(w.home, "cd")
	w.env["SOTO_CD_FILE"] = cdFile
	dir := w.workspace("checkout", "x")
	writeFile(t, filepath.Join(dir, "web", "fail"), "", 0o644)

	script := `echo "${SOTO_CD_FILE-unset}|${SOTO_BRANCH-unset}" > exec.out; echo from-command; test ! -e fail`
	res := w.fails(1, w.home, "exec", "-p", "checkout", "x", "--", "sh", "-c", script)

	wantEqual(t, res.stdout, "from-command\nfrom-command\n")
	wantEqual(t, strings.Contains(res.stderr, "from-command"), false)
	wantContains(t, res.stderr, "api  ok\n")
	wantContains(t, res.stderr, "web  failed   exit status 1")
	wantEqual(t, readFile(t, filepath.Join(dir, "api", "exec.out")), "unset|unset\n")
	wantEqual(t, readFile(t, filepath.Join(dir, "web", "exec.out")), "unset|unset\n")
	wantEqual(t, exists(cdFile), false)
}

func TestExecWithoutBranchUsesWorkspaceOfCurrentDirectory(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group("checkout", api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")
	dir := w.workspace("checkout", "x")

	w.ok(filepath.Join(dir, "web"), "exec", "--", "touch", "here")
	wantEqual(t, exists(filepath.Join(dir, "api", "here")), true)
	wantEqual(t, exists(filepath.Join(dir, "web", "here")), true)

	// The command sees the worktree in PWD, also when soto runs elsewhere.
	res := w.ok(w.home, "exec", "-p", "checkout", "x", "--", "printenv", "PWD")
	wantEqual(t, res.stdout, filepath.Join(dir, "api")+"\n"+filepath.Join(dir, "web")+"\n")

	res = w.fails(1, api, "exec", "--", "touch", "here")
	wantContains(t, res.stderr, "not inside a workspace of project \"api\"; pass the branch")
	wantEqual(t, exists(filepath.Join(api, "here")), false)
}

func TestExecChecksWorkspaceBeforeItRuns(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group("checkout", api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")
	dir := w.workspace("checkout", "x")
	git(t, web, "worktree", "remove", filepath.Join(dir, "web"))

	res := w.fails(1, w.home, "exec", "-p", "checkout", "x", "--", "touch", "here")
	wantContains(t, res.stderr, "web: no worktree at")
	wantContains(t, res.stderr, "soto create -p checkout x")
	wantEqual(t, exists(filepath.Join(dir, "api", "here")), false)

	res = w.fails(1, w.home, "exec", "-p", "checkout", "missing", "--", "true")
	wantContains(t, res.stderr, "the workspace \"missing\" of project \"checkout\" does not exist")
}

func TestExecRefusesWorktreeWhoseDirectoryIsMissing(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group("checkout", api, web)
	w.ok(w.home, "create", "-p", "checkout", "x")
	dir := w.workspace("checkout", "x")

	// Git still lists the worktree after its directory is deleted.
	if err := os.RemoveAll(filepath.Join(dir, "web")); err != nil {
		t.Fatal(err)
	}

	res := w.fails(1, w.home, "exec", "-p", "checkout", "x", "--", "touch", "here")
	wantContains(t, res.stderr, "web: the worktree")
	wantContains(t, res.stderr, "worktree prune")
	wantEqual(t, exists(filepath.Join(dir, "api", "here")), false)
}

func TestExecLetsInterruptedCommandCleanUp(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	dir := w.workspace("api", "x")

	res := w.interrupt(filepath.Join(dir, "ready"), api, "exec", "x", "--", "sh", "-c", waitForTerm)

	wantEqual(t, res.code, 1)
	wantEqual(t, exists(filepath.Join(dir, "stopped")), true)
}

func TestExecRequiresCommandAfterDash(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")

	for _, args := range [][]string{
		{"exec", "x"},
		{"exec", "x", "--"},
		{"exec", "x", "y", "--", "true"},
		{"exec", "", "--", "true"},
	} {
		res := w.fails(2, api, args...)
		wantContains(t, res.stderr, "Run 'soto --help' for usage.")
	}
}

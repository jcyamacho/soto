package cli_test

import (
	"path/filepath"
	"testing"
)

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

func TestProgramsGetTheEnvironmentOfTheRun(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "project", "add")

	seen := filepath.Join(w.home, "seen")
	w.env["HOME"] = w.home
	w.env["SOTO_CD_FILE"] = filepath.Join(w.home, "cd")
	w.env["EDITOR"] = `FILE=seen sh -c 'echo "$HOME|${SOTO_CD_FILE-unset}" > "$HOME/$FILE"'`
	w.ok(api, "project", "setup")
	wantEqual(t, readFile(t, seen), w.home+"|unset\n")

	hook := "#!/bin/sh\necho \"$HOME|${SOTO_CD_FILE-unset}|$PWD\" > \"$HOME/seen\"\n"
	writeFile(t, filepath.Join(api, ".git", "hooks", "post-checkout"), hook, 0o755)
	w.ok(api, "create", "x")
	wantContains(t, readFile(t, seen), w.home+"|unset|")
}

func TestIgnoresRepositoryThatCallerSelects(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.ok(api, "project", "add")

	// Git sets these variables for a hook in a linked worktree of web.
	linked := filepath.Join(w.home, "linked")
	git(t, web, "worktree", "add", "--quiet", "-b", "linked", linked)
	gitDir := git(t, linked, "rev-parse", "--absolute-git-dir")
	w.env["GIT_DIR"] = gitDir
	w.env["GIT_INDEX_FILE"] = filepath.Join(gitDir, "index")

	w.ok(api, "create", "x")

	wantEqual(t, hasBranch(api, "x"), true)
	wantEqual(t, hasBranch(web, "x"), false)
	wantEqual(t, git(t, w.workspace("api", "x"), "status", "--porcelain"), "")

	res := w.ok(api, "exec", "x", "--", "sh", "-c", `echo "${GIT_DIR-unset}|${GIT_INDEX_FILE-unset}"`)
	wantEqual(t, res.stdout, "unset|unset\n")
}

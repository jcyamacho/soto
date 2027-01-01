package cli_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateRegistersRepositoryAndStartsFromRemote(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")

	// The clone does not have this commit until soto fetches.
	w.push(filepath.Join(w.home, "remotes", "api.git"), "main", "later.txt")

	res := w.ok(api, "create", "fix-login")

	dir := w.workspace("api", "fix-login")
	wantEqual(t, res.stdout, dir+"\n")
	wantContains(t, res.stderr, `registered project "api" at ~/code/api`)
	wantContains(t, res.stderr, "api  created  fix-login from origin/main")
	wantEqual(t, readFile(t, filepath.Join(w.config, "projects", "api", "project.toml")), "path = \"~/code/api\"\n")

	wantEqual(t, git(t, dir, "branch", "--show-current"), "fix-login")
	wantEqual(t, exists(filepath.Join(dir, "later.txt")), true)
	wantEqual(t, gitSucceeds(dir, "rev-parse", "--verify", "--quiet", "fix-login@{upstream}"), false)
}

func TestCreateCasesOfRepositoryProject(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	git(t, api, "branch", "local-only")
	w.push(filepath.Join(w.home, "remotes", "api.git"), "remote-only", "remote.txt")

	res := w.ok(api, "create", "local-only")
	wantContains(t, res.stderr, "api  reused   local-only")

	res = w.ok(api, "create", "remote-only")
	wantContains(t, res.stderr, "api  tracked  remote-only from origin/remote-only")
	dir := w.workspace("api", "remote-only")
	wantEqual(t, git(t, dir, "rev-parse", "--abbrev-ref", "remote-only@{upstream}"), "origin/remote-only")
	wantEqual(t, exists(filepath.Join(dir, "remote.txt")), true)

	res = w.ok(api, "create", "remote-only")
	wantContains(t, res.stderr, "api  exists   remote-only")
	wantEqual(t, res.stdout, dir+"\n")
}

func TestCreateGroupWithMembersInDifferentCases(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.push(filepath.Join(w.home, "remotes", "web.git"), "promo-codes", "promo.txt")

	agents := filepath.Join(w.config, "projects", "checkout", "files", "AGENTS.md")
	writeFile(t, agents, "notes\n", 0o644)

	res := w.ok(w.home, "create", "-p", "checkout", "promo-codes")

	dir := w.workspace("checkout", "promo-codes")
	wantEqual(t, res.stdout, dir+"\n")
	wantContains(t, res.stderr, "api  created  promo-codes from origin/main")
	wantContains(t, res.stderr, "web  tracked  promo-codes from origin/promo-codes")
	wantEqual(t, git(t, filepath.Join(dir, "api"), "branch", "--show-current"), "promo-codes")
	wantEqual(t, git(t, filepath.Join(dir, "web"), "branch", "--show-current"), "promo-codes")

	target, err := os.Readlink(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, target, agents)

	res = w.ok(w.home, "create", "-p", "checkout", "promo-codes")
	wantContains(t, res.stderr, "api  exists   promo-codes")
	wantContains(t, res.stderr, "web  exists   promo-codes")
	wantEqual(t, strings.Contains(res.stderr, "warning"), false)
}

func TestCreateSelectsGroupFromInsideMemberWorktree(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(w.home, "create", "-p", "checkout", "first")

	res := w.ok(w.workspace("checkout", "first", "api"), "create", "second")

	wantEqual(t, res.stdout, w.workspace("checkout", "second")+"\n")
	wantEqual(t, exists(w.workspace("checkout", "second", "web")), true)
}

func TestCreateDoesNotReplaceExistingFileWithLink(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.group(api)
	writeFile(t, filepath.Join(w.config, "projects", "checkout", "files", "api"), "collides with the member\n", 0o644)

	res := w.ok(w.home, "create", "-p", "checkout", "x")

	wantContains(t, res.stderr, "warning: ")
	wantEqual(t, git(t, w.workspace("checkout", "x", "api"), "branch", "--show-current"), "x")
}

func TestCreateInCloneThatFetchesOneBranch(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	w.push(remote, "other", "other.txt")
	w.push(remote, "release", "release.txt")
	api := w.clone(remote, "code/api", "--single-branch", "--branch", "main")

	res := w.ok(api, "create", "other")
	wantContains(t, res.stderr, "api  tracked  other from origin/other")
	wantEqual(t, exists(w.workspace("api", "other", "other.txt")), true)

	res = w.ok(api, "create", "--base", "origin/release", "hotfix")
	wantContains(t, res.stderr, "api  created  hotfix from origin/release")
	wantEqual(t, exists(w.workspace("api", "hotfix", "release.txt")), true)
}

func TestCreateFailedCheckCreatesNothing(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	git(t, web, "switch", "--quiet", "--create", "busy")

	res := w.fails(1, w.home, "create", "-p", "checkout", "busy")

	wantEqual(t, res.stdout, "")
	wantContains(t, res.stderr, `web: branch "busy" is checked out in`)
	wantEqual(t, exists(w.workspaces("checkout")), false)
	wantEqual(t, hasBranch(api, "busy"), false)
}

func TestCreateReportsEveryFailedCheck(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	git(t, api, "switch", "--quiet", "--create", "busy")
	git(t, web, "switch", "--quiet", "--create", "busy")

	res := w.fails(1, w.home, "create", "-p", "checkout", "busy")

	wantContains(t, res.stderr, "soto: api: branch")
	wantContains(t, res.stderr, "\nsoto: web: branch")
	wantEqual(t, strings.Count(res.stderr, "\n"), 2)
}

func TestCreateContinuesAfterFailureAndSecondRunCompletes(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)

	// The lock passes the check step and makes Git fail when it creates the
	// branch.
	lock := filepath.Join(web, ".git", "refs", "heads", "x.lock")
	writeFile(t, lock, "", 0o644)

	res := w.fails(1, w.home, "create", "-p", "checkout", "x")
	wantEqual(t, res.stdout, "")
	wantContains(t, res.stderr, "api  created  x from origin/main")
	wantContains(t, res.stderr, "web  failed")

	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}

	res = w.ok(w.home, "create", "-p", "checkout", "x")
	wantContains(t, res.stderr, "api  exists   x")
	wantContains(t, res.stderr, "web  created  x from origin/main")
	wantEqual(t, res.stdout, w.workspace("checkout", "x")+"\n")
}

func TestCreateTwoBranchesWithTheSameDirectoryName(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "feature/x")
	wantEqual(t, exists(w.workspace("api", "feature-x")), true)

	res := w.fails(1, api, "create", "feature-x")
	wantContains(t, res.stderr, `is used by branch "feature/x"`)
	wantEqual(t, hasBranch(api, "feature-x"), false)

	res = w.fails(1, api, "switch", "feature-x")
	wantContains(t, res.stderr, "does not exist")

	res = w.fails(1, api, "remove", "feature-x")
	wantContains(t, res.stderr, "does not exist")
	wantEqual(t, exists(w.workspace("api", "feature-x")), true)
}

func TestCreateFailsWhenProjectIDIsInUse(t *testing.T) {
	w := newWorld(t)
	w.ok(w.repo("api"), "create", "x")
	other := w.clone(w.remote("api-two"), "other/api")

	res := w.fails(1, other, "create", "x")

	wantContains(t, res.stderr, "soto project add --id <id> "+other)
	wantEqual(t, hasBranch(other, "x"), false)
}

func TestCreateOutsideRepositoryExplainsProjectOption(t *testing.T) {
	w := newWorld(t)

	res := w.fails(1, w.home, "create", "x")

	wantContains(t, res.stderr, "pass -p <project>")
	wantContains(t, res.stderr, "not a git repository")
}

func TestCreateWithoutRemoteStartsFromCurrentBranch(t *testing.T) {
	w := newWorld(t)
	local := w.localRepo("local")

	res := w.ok(local, "create", "x")

	wantContains(t, res.stderr, "local  created  x from main")
}

func TestCreateWithoutRemoteStartsFromConfiguredBase(t *testing.T) {
	w := newWorld(t)
	local := w.localRepo("local")
	w.ok(local, "project", "add")
	w.setBase("local", local, "main")
	git(t, local, "switch", "--quiet", "--create", "other")
	commitFile(t, local, "other.txt")

	res := w.ok(local, "create", "x")

	wantContains(t, res.stderr, "local  created  x from main")
	wantEqual(t, exists(w.workspace("local", "x", "other.txt")), false)
}

func TestCreateStartsFromConfiguredBaseOfRemote(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api")
	w.setBase("api", api, "develop")
	w.push(remote, "develop", "develop.txt")

	res := w.ok(api, "create", "x")

	wantContains(t, res.stderr, "api  created  x from origin/develop")
	wantEqual(t, exists(w.workspace("api", "x", "develop.txt")), true)
}

func TestCreateStartsFromRemoteBranchAndNotFromTagWithItsName(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api")
	w.push(remote, "main", "new.txt")
	git(t, remote, "tag", "main", "main~1")

	w.ok(api, "create", "x")

	wantEqual(t, exists(w.workspace("api", "x", "new.txt")), true)
}

func TestCreateDoesNotReadRemoteBranchNameAsOption(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api")
	branch := "--upload-pack=touch${IFS}injected;git-upload-pack"
	git(t, remote, "update-ref", "refs/heads/"+branch, "main")
	git(t, remote, "symbolic-ref", "HEAD", "refs/heads/"+branch)

	res := w.ok(api, "create", "x")

	wantContains(t, res.stderr, "x from origin/"+branch)
	wantEqual(t, exists(filepath.Join(api, "injected")), false)
}

func TestCreateCompletesWorktreeAfterInterruptedCheckout(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	w.push(remote, "main", "slow.txt")
	api := w.clone(remote, "code/api")
	ready := filepath.Join(w.home, "ready")

	// The filter makes the first checkout wait.
	writeFile(t, filepath.Join(api, ".git", "info", "attributes"), "slow.txt filter=slow\n", 0o644)
	git(t, api, "config", "filter.slow.smudge", fmt.Sprintf("test -e '%s' || { touch '%s'; sleep 3; }; cat", ready, ready))

	res := w.interrupt(ready, api, "create", "x")
	wantEqual(t, res.code, 1)

	w.ok(api, "create", "x")

	dir := w.workspace("api", "x")
	wantEqual(t, exists(filepath.Join(dir, "slow.txt")), true)
	wantEqual(t, git(t, dir, "status", "--porcelain"), "")
	wantContains(t, w.ok(api, "remove", "x").stderr, "branch deleted")
}

func TestCreateReportsThatGitCannotRun(t *testing.T) {
	w := newSerialWorld(t)
	api := w.repo("api")
	w.ok(api, "project", "add")
	t.Setenv("PATH", t.TempDir())

	for _, args := range [][]string{{"create", "x"}, {"create", "-p", "api", "x"}, {"project", "add"}} {
		res := w.fails(1, api, args...)
		wantContains(t, res.stderr, "executable file not found")
		wantEqual(t, strings.Contains(res.stderr, "not a valid branch name"), false)
		wantEqual(t, strings.Contains(res.stderr, "Git repository"), false)
	}
}

func TestCreateSuggestsCommandThatWorksForPathWithSpecialCharacters(t *testing.T) {
	w := newWorld(t)
	api := w.clone(w.remote("api"), "it's my code/api")
	w.ok(api, "create", "x")

	if err := os.RemoveAll(w.workspace("api", "x")); err != nil {
		t.Fatal(err)
	}

	res := w.fails(1, api, "create", "x")

	_, command, found := strings.Cut(res.stderr, "; run: ")
	wantEqual(t, found, true)

	if out, err := exec.Command("sh", "-c", command).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", command, err, out)
	}

	w.ok(api, "create", "x")
}

func TestCreateRefusesDestinationWithOtherFiles(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	notes := w.workspace("api", "x", "notes.txt")
	writeFile(t, notes, "mine\n", 0o644)

	res := w.fails(1, api, "create", "x")

	wantContains(t, res.stderr, "exists and is not a worktree of")
	wantEqual(t, hasBranch(api, "x"), false)
	wantEqual(t, readFile(t, notes), "mine\n")
}

func TestCreateRefusesInvalidProjectPath(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	linked := filepath.Join(w.home, "linked")
	git(t, api, "worktree", "add", "--quiet", "-b", "linked", linked)
	plain := filepath.Join(w.home, "plain")
	writeFile(t, filepath.Join(plain, "notes.txt"), "notes\n", 0o644)

	for path, reason := range map[string]string{
		filepath.Join(w.home, "missing"): "does not exist",
		plain:                            "is not a Git repository",
		w.remote("bare"):                 "is a bare repository",
		linked:                           "is not the main worktree",
	} {
		w.setBase("broken", path, "main")

		res := w.fails(1, w.home, "create", "-p", "broken", "x")

		wantContains(t, res.stderr, reason)
		wantEqual(t, exists(w.workspaces("broken")), false)
	}
}

func TestCreateRefusesConfiguredBaseThatRemoteDeleted(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	w.push(remote, "develop", "develop.txt")
	api := w.clone(remote, "code/api")
	w.setBase("api", api, "develop")
	git(t, remote, "branch", "-D", "develop")

	res := w.fails(1, api, "create", "x")

	wantContains(t, res.stderr, `the base branch "develop" does not exist on the remote "origin"`)
	wantEqual(t, hasBranch(api, "x"), false)

	// A branch that exists needs no base.
	git(t, api, "branch", "existing")
	w.ok(api, "create", "existing")
}

func TestCreateWithoutRemoteIgnoresTagWithTheNameOfTheBase(t *testing.T) {
	w := newWorld(t)
	local := w.localRepo("local")
	git(t, local, "tag", "main")
	commitFile(t, local, "second.txt")

	res := w.ok(local, "create", "from-current")

	wantContains(t, res.stderr, "local  created  from-current from main")
	wantEqual(t, exists(w.workspace("local", "from-current", "second.txt")), true)

	w.setBase("local", local, "main")
	w.ok(local, "create", "from-key")

	wantEqual(t, exists(w.workspace("local", "from-key", "second.txt")), true)
	wantContains(t, w.ok(local, "remove", "from-key").stderr, "branch deleted")
}

func TestCreateInParallelFetchesNewCommits(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api")
	w.ok(api, "project", "add")
	w.push(remote, "main", "new.txt")

	for i, res := range w.createInParallel(api, 6) {
		wantEqual(t, res.code, 0)
		wantEqual(t, res.stderr, fmt.Sprintf("api  created  parallel-%d from origin/main\n", i))
	}
}

func TestCreateInParallelTracksRemoteBranches(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	const count = 6

	for i := range count {
		git(t, remote, "branch", fmt.Sprintf("parallel-%d", i), "main")
	}

	// This clone also has to change its fetch settings for each branch.
	api := w.clone(remote, "code/api", "--single-branch")
	w.ok(api, "project", "add")

	for i, res := range w.createInParallel(api, count) {
		branch := fmt.Sprintf("parallel-%d", i)
		wantEqual(t, res.stderr, fmt.Sprintf("api  tracked  %s from origin/%s\n", branch, branch))
		wantEqual(t, git(t, api, "for-each-ref", "--format=%(upstream)", "refs/heads/"+branch), "refs/remotes/origin/"+branch)
	}
}

func TestCreateInParallelRegistersRepositoryOnce(t *testing.T) {
	w := newWorld(t)
	local := w.localRepo("local")
	registered := 0

	for _, res := range w.createInParallel(local, 6) {
		wantEqual(t, res.code, 0)
		registered += strings.Count(res.stderr, "registered project")
	}

	wantEqual(t, registered, 1)
}

func TestCreateNoFetchUsesLocalRemoteState(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.push(filepath.Join(w.home, "remotes", "api.git"), "main", "later.txt")

	w.ok(api, "create", "--no-fetch", "x")

	wantEqual(t, exists(w.workspace("api", "x", "later.txt")), false)
}

func TestCreateUsesLocalStateWhenRemoteIsUnreachable(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	w.push(remote, "shared", "shared.txt")
	api := w.clone(remote, "code/api")
	w.goOffline()

	res := w.ok(api, "create", "x")
	wantContains(t, res.stderr, `warning: api: cannot reach remote "origin"`)
	wantContains(t, res.stderr, "api  created  x from origin/main")

	res = w.ok(api, "create", "shared")
	wantContains(t, res.stderr, "warning: api: ")
	wantContains(t, res.stderr, "api  tracked  shared from origin/shared")

	// The remote has no part in these cases, so soto gives no warning.
	wantEqual(t, w.ok(api, "create", "x").stderr, "api  exists   x\n")
	wantEqual(t, w.ok(api, "create", "--no-fetch", "y").stderr, "api  created  y from origin/main\n")

	wantContains(t, w.ok(api, "remove", "x").stderr, "branch deleted")
}

func TestCreateReportsUnreachableRemoteWithOtherFailedChecks(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	git(t, api, "remote", "set-head", "origin", "--delete")
	w.goOffline()

	res := w.fails(1, api, "create", "x")

	wantContains(t, res.stderr, `cannot reach remote "origin"`)
	wantContains(t, res.stderr, "\nsoto: api: cannot determine the base of the new branch")
	wantEqual(t, hasBranch(api, "x"), false)
}

func TestCreateInGroupWithOneUnreachableRemote(t *testing.T) {
	w := newWorld(t)
	api, web, tools := w.repo("api"), w.repo("web"), w.localRepo("tools")
	w.group(api, web, tools)

	if err := os.RemoveAll(filepath.Join(w.home, "remotes", "web.git")); err != nil {
		t.Fatal(err)
	}

	res := w.ok(w.home, "create", "-p", "checkout", "x")

	wantContains(t, res.stderr, "warning: web: ")
	wantEqual(t, strings.Count(res.stderr, "warning"), 1)
	wantContains(t, res.stderr, "api    created  x from origin/main")
	wantContains(t, res.stderr, "web    created  x from origin/main")
	wantContains(t, res.stderr, "tools  created  x from main")
}

func TestCreateUsesTheOnlyRemoteWhateverItsName(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api", "--origin", "github")
	w.push(remote, "main", "new.txt")
	w.push(remote, "shared", "shared.txt")

	wantContains(t, w.ok(api, "create", "x").stderr, "api  created  x from github/main")
	wantEqual(t, exists(w.workspace("api", "x", "new.txt")), true)
	wantContains(t, w.ok(api, "create", "shared").stderr, "api  tracked  shared from github/shared")
	wantContains(t, w.ok(api, "remove", "x").stderr, "branch deleted")
}

func TestCreateAsksForRemoteWhenSeveralCouldBeMeant(t *testing.T) {
	w := newWorld(t)
	remote := w.remote("api")
	api := w.clone(remote, "code/api", "--origin", "github")
	git(t, api, "remote", "add", "gitlab", remote)

	res := w.fails(1, api, "create", "x")
	wantContains(t, res.stderr, "none of the remotes github, gitlab is named origin; set remote in ")

	file := filepath.Join(w.config, "projects", "api", "project.toml")
	writeFile(t, file, readFile(t, file)+"remote = \"github\"\n", 0o644)
	wantContains(t, w.ok(api, "create", "x").stderr, "x from github/main")

	git(t, api, "remote", "add", "origin", remote)
	writeFile(t, file, fmt.Sprintf("path = %q\n", api), 0o644)
	wantContains(t, w.ok(api, "create", "y").stderr, "y from origin/main")
}

func TestCreateBeforeTheFirstPush(t *testing.T) {
	w := newWorld(t)
	local := w.localRepo("local")
	remote := filepath.Join(w.home, "remotes", "local.git")
	git(t, w.home, "init", "--quiet", "--bare", remote)
	git(t, local, "remote", "add", "origin", remote)

	wantContains(t, w.ok(local, "create", "x").stderr, "local  created  x from main")
	wantContains(t, w.ok(local, "create", "--no-fetch", "y").stderr, "local  created  y from main")
	wantContains(t, w.ok(local, "remove", "x").stderr, "branch deleted")

	w.setBase("local", local, "main")
	wantContains(t, w.ok(local, "create", "z").stderr, "local  created  z from main")

	git(t, local, "push", "--quiet", "origin", "main")
	wantContains(t, w.ok(local, "create", "after").stderr, "local  created  after from origin/main")
}

func TestCreateRejectsInvalidBranchName(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")

	res := w.fails(1, api, "create", "bad..name")

	wantContains(t, res.stderr, "not a valid branch name")
}

func TestCreateRunsSetupScript(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)

	script := "#!/bin/sh\n" +
		"echo \"$SOTO_PROJECT|$SOTO_BRANCH|$SOTO_SOURCE|$SOTO_WORKTREE|$SOTO_WORKSPACE|$PWD|${SOTO_CD_FILE-unset}\" > setup.out\n" +
		"echo from-script\n"
	writeFile(t, filepath.Join(w.config, "projects", "api", "setup"), script, 0o755)
	writeFile(t, filepath.Join(w.config, "projects", "web", "setup"), "#!/bin/sh\nexit 3\n", 0o755)

	w.env["SOTO_CD_FILE"] = filepath.Join(w.home, "cd")

	res := w.fails(1, w.home, "create", "-p", "checkout", "x")

	dir := w.workspace("checkout", "x")
	worktree := filepath.Join(dir, "api")
	wantEqual(t, res.stdout, "")
	wantContains(t, res.stderr, "from-script")
	wantContains(t, res.stderr, "web  setup-failed")

	want := strings.Join([]string{"api", "x", api, worktree, dir, worktree, "unset"}, "|")
	wantEqual(t, readFile(t, filepath.Join(worktree, "setup.out")), want+"\n")

	// The scripts do not run again for worktrees that exist.
	if err := os.Remove(filepath.Join(worktree, "setup.out")); err != nil {
		t.Fatal(err)
	}
	w.ok(w.home, "create", "-p", "checkout", "x")
	wantEqual(t, exists(filepath.Join(worktree, "setup.out")), false)
}

func TestCreateLetsInterruptedSetupScriptCleanUp(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "project", "add")
	writeFile(t, filepath.Join(w.config, "projects", "api", "setup"), "#!/bin/sh\n"+waitForTerm+"\n", 0o755)
	dir := w.workspace("api", "x")

	res := w.interrupt(filepath.Join(dir, "ready"), api, "create", "x")

	wantEqual(t, res.code, 1)
	wantEqual(t, exists(filepath.Join(dir, "stopped")), true)
}

func TestCreateSetupScriptOptions(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "project", "add")
	script := filepath.Join(w.config, "projects", "api", "setup")
	writeFile(t, script, "#!/bin/sh\ntouch setup.out\n", 0o644)

	res := w.fails(1, api, "create", "not-executable")
	wantContains(t, res.stderr, "api  setup-failed")
	wantContains(t, res.stderr, "is not executable")

	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}

	w.ok(api, "create", "--no-setup", "skipped")
	wantEqual(t, exists(w.workspace("api", "skipped", "setup.out")), false)

	w.fails(2, api, "create", "--setup", "--no-setup", "skipped")
}

func TestCreateRunsFailedSetupScriptAgainOnRequest(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)

	network := filepath.Join(w.home, "network")
	script := "#!/bin/sh\ntest -e '" + network + "' && touch setup.out\n"
	writeFile(t, filepath.Join(w.config, "projects", "api", "setup"), script, 0o755)

	res := w.fails(1, w.home, "create", "-p", "checkout", "x")
	wantContains(t, res.stderr, "; run it again with: soto create -p checkout --setup x")

	writeFile(t, network, "", 0o644)
	done := w.workspace("checkout", "x", "api", "setup.out")

	w.ok(w.home, "create", "-p", "checkout", "x")
	wantEqual(t, exists(done), false)

	res = w.ok(w.home, "create", "-p", "checkout", "--setup", "x")
	wantContains(t, res.stderr, "api  exists   x")
	wantEqual(t, exists(done), true)
}

func TestCreateRunsGroupSetupScriptAfterTheMembers(t *testing.T) {
	w := newWorld(t)
	w.group(w.repo("api"), w.repo("web"))
	log := filepath.Join(w.home, "setup.log")

	for _, id := range []string{"api", "web"} {
		w.script(id, "setup", "echo $SOTO_PROJECT >> '"+log+"'")
	}

	w.script("checkout", "setup", "test -d api && test -d web || exit 1\n"+
		"echo \"$SOTO_PROJECT|$SOTO_BRANCH|$SOTO_WORKSPACE|$PWD|${SOTO_SOURCE-unset}|${SOTO_WORKTREE-unset}\" >> '"+log+"'\n"+
		"echo from-script")

	w.ok(w.home, "create", "-p", "checkout", "--no-setup", "skipped")
	wantEqual(t, exists(log), false)

	res := w.ok(w.home, "create", "-p", "checkout", "x")

	dir := w.workspace("checkout", "x")
	wantEqual(t, res.stdout, dir+"\n")
	wantContains(t, res.stderr, "from-script")

	want := "api\nweb\n" + strings.Join([]string{"checkout", "x", dir, dir, "unset", "unset"}, "|") + "\n"
	wantEqual(t, readFile(t, log), want)

	// The scripts do not run again for a complete workspace.
	w.ok(w.home, "create", "-p", "checkout", "x")
	wantEqual(t, readFile(t, log), want)
}

func TestCreateRunsGroupSetupScriptOnlyWhenEveryMemberIsReady(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	done := filepath.Join(w.home, "done")
	w.script("checkout", "setup", "touch '"+done+"'")

	// The lock makes Git fail when it creates the branch.
	lock := filepath.Join(web, ".git", "refs", "heads", "x.lock")
	writeFile(t, lock, "", 0o644)
	w.fails(1, w.home, "create", "-p", "checkout", "x")
	wantEqual(t, exists(done), false)

	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}

	w.script("web", "setup", "exit 3")
	w.fails(1, w.home, "create", "-p", "checkout", "x")
	wantEqual(t, exists(done), false)

	w.script("web", "setup", "exit 0")
	w.ok(w.home, "create", "-p", "checkout", "--setup", "x")
	wantEqual(t, exists(done), true)
}

func TestCreateReportsFailedGroupSetupScript(t *testing.T) {
	w := newWorld(t)
	w.group(w.repo("api"))
	w.script("checkout", "setup", "exit 3")

	res := w.fails(1, w.home, "create", "-p", "checkout", "x")

	wantEqual(t, res.stdout, "")
	wantContains(t, res.stderr, "checkout  setup-failed  ")
	wantContains(t, res.stderr, "exit status 3; run it again with: soto create -p checkout --setup x")
}

func TestScriptsOfRepositoryProjectRunOnce(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "project", "add")
	log := filepath.Join(w.home, "scripts.log")
	w.script("api", "setup", "echo setup >> '"+log+"'")
	w.script("api", "teardown", "echo teardown >> '"+log+"'")

	w.ok(api, "create", "x")
	w.ok(api, "remove", "x")

	wantEqual(t, readFile(t, log), "setup\nteardown\n")
}

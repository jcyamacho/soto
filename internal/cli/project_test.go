package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

	// A group with an invalid member is invalid too.
	writeFile(t, filepath.Join(w.config, "projects", "all", "project.toml"), `members = ["api", "broken"]`, 0o644)
	res = w.ok(w.home, "project", "list")
	wantContains(t, strings.Join(strings.Fields(res.stdout), " "), "PROJECT FORM SOURCE STATE all - - invalid api repository")
	wantContains(t, res.stderr, "all/project.toml: member \"broken\": ")

	// A command that needs the invalid project names the file and the rule.
	res = w.fails(1, w.home, "list", "-p", "broken")
	wantContains(t, res.stderr, "broken/project.toml")
}

func TestProjectListShowsRepositoryThatSotoCannotUse(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "project", "add")
	breakRepository(t, api)

	// For a path below a file, the system reports another reason than for a path
	// that does not exist.
	file := filepath.Join(w.home, "file")
	writeFile(t, file, "", 0o644)
	below := filepath.Join(file, "repo")
	writeFile(t, filepath.Join(w.config, "projects", "below", "project.toml"), fmt.Sprintf("path = %q\n", below), 0o644)

	res := w.ok(w.home, "project", "list")

	table := strings.Join(strings.Fields(res.stdout), " ")
	wantContains(t, table, "api repository "+api+" unusable")
	wantContains(t, table, "below repository "+below+" unusable")
	wantContains(t, res.stderr, `soto: project "api": path `+api+" is not a Git repository that soto can use: ")
	wantContains(t, res.stderr, `soto: project "below": `)
}

func TestProjectScriptCommandsCreateScriptFromTemplate(t *testing.T) {
	for command, title := range map[string]string{
		"setup":    "# Setup script for new worktrees of this project.",
		"teardown": "# Teardown script for worktrees of this project.",
	} {
		t.Run(command, func(t *testing.T) {
			w := newWorld(t)
			api := w.repo("api")
			w.group(api)
			w.env["EDITOR"] = "true"

			w.ok(api, "project", command)

			script := filepath.Join(w.config, "projects", "api", command)
			wantContains(t, readFile(t, script), title)

			// Each template works without changes.
			w.ok(api, "create", "x")
			w.ok(api, "remove", "x")

			// An existing script stays as it is.
			writeFile(t, script, "#!/bin/sh\n", 0o755)
			w.ok(api, "project", command)
			wantEqual(t, readFile(t, script), "#!/bin/sh\n")

			res := w.fails(1, w.home, "project", command, "-p", "checkout")
			wantContains(t, res.stderr, "group project")
		})
	}
}

func TestProjectSetupLetsInterruptedEditorCleanUp(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "project", "add")

	editor := filepath.Join(w.home, "editor")
	writeFile(t, editor, "#!/bin/sh\n"+waitForTerm+"\n", 0o755)
	w.env["EDITOR"] = editor

	res := w.interrupt(filepath.Join(api, "ready"), api, "project", "setup")

	wantEqual(t, res.code, 1)
	wantEqual(t, exists(filepath.Join(api, "stopped")), true)
}

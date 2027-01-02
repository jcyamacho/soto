package cli_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const escape = "\x1b["

// withoutEscapes removes the text styles, and the progress line that a slow
// computer shows.
func withoutEscapes(text string) string {
	return regexp.MustCompile(`\x1b\[\?25l.*\x1b\[\?25h|\x1b\[\d*m`).ReplaceAllString(text, "")
}

func TestTerminalGetsThePlainTextWithColor(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(api, "create", "clean")
	w.ok(api, "create", "feature/dirty")
	w.ok(w.home, "create", "-p", "checkout", "promo")
	writeFile(t, w.workspace("api", "feature-dirty", "new.txt"), "work\n", 0o644)

	commands := [][]string{
		{"list"},
		{"project", "list"},
		{"create", "-p", "checkout", "promo"},
		{"exec", "-p", "checkout", "promo", "--", "true"},
		{"exec", "-p", "checkout", "promo", "--", "false"},
		{"remove", "-p", "api", "feature/dirty", "missing"},
		{"unknown"},
	}

	for _, args := range commands {
		w.stdoutIsTerminal, w.stderrIsTerminal = false, false
		want := w.run(w.home, args...)

		w.stdoutIsTerminal, w.stderrIsTerminal = true, true
		got := w.run(w.home, args...)

		if !strings.Contains(got.stdout+got.stderr, escape) {
			t.Errorf("soto %v: no color on a terminal", args)
		}

		wantEqual(t, strings.Contains(want.stdout+want.stderr, escape), false)
		wantEqual(t, withoutEscapes(got.stdout), want.stdout)
		wantEqual(t, withoutEscapes(got.stderr), want.stderr)
		wantEqual(t, got.code, want.code)
	}
}

func TestOnlyTheStreamOnATerminalGetsColor(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.ok(api, "create", "x")
	w.ok(web, "create", "x")
	breakWorktree(t, w.workspace("web", "x"))

	w.stderrIsTerminal = true
	res := w.fails(1, w.home, "list")
	wantEqual(t, strings.Contains(res.stdout, escape), false)
	wantContains(t, res.stderr, escape)

	w.stdoutIsTerminal, w.stderrIsTerminal = true, false
	res = w.fails(1, w.home, "list")
	wantContains(t, res.stdout, escape)
	wantEqual(t, strings.Contains(res.stderr, escape), false)
}

func TestUserCanTurnColorOff(t *testing.T) {
	for _, variable := range []string{"NO_COLOR=1", "TERM=dumb", "TERM="} {
		t.Run(variable, func(t *testing.T) {
			w := newWorld(t)
			w.ok(w.repo("api"), "create", "x")
			w.stdoutIsTerminal = true

			name, value, _ := strings.Cut(variable, "=")
			w.env[name] = value

			res := w.ok(w.home, "list")
			wantEqual(t, strings.Contains(res.stdout, escape), false)
		})
	}
}

func TestTerminalShowsProgressDuringAFetch(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "merged")
	git(t, api, "config", "remote.origin.uploadpack", "sleep 0.5; git-upload-pack")

	const progress = "Checking api "

	res := w.ok(api, "create", "first")
	wantEqual(t, strings.Contains(res.stderr, progress), false)

	w.stderrIsTerminal = true
	res = w.ok(api, "create", "second")
	wantContains(t, res.stderr, progress)
	wantContains(t, res.stderr, "\r"+escape+"K"+escape+"?25hapi  ")
	wantEqual(t, res.stdout, w.workspace("api", "second")+"\n")

	res = w.ok(api, "remove", "--merged")
	wantContains(t, res.stderr, progress)

	w.env["TERM"] = "dumb"
	res = w.ok(api, "create", "third")
	wantEqual(t, strings.Contains(res.stderr, progress), false)
}

func TestTerminalShowsProgressForEachWorktree(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")

	hooks := filepath.Join(api, ".git", "hooks")
	writeFile(t, filepath.Join(hooks, "post-checkout"), "#!/bin/sh\nsleep 0.5\n", 0o755)

	const erased = "\r" + escape + "K" + escape + "?25hapi  "

	w.stderrIsTerminal = true
	res := w.ok(api, "create", "x")
	wantContains(t, res.stderr, "Creating api ")
	wantContains(t, res.stderr, erased)

	// Git runs this hook when it deletes the branch.
	writeFile(t, filepath.Join(hooks, "reference-transaction"), "#!/bin/sh\nsleep 0.5\n", 0o755)
	w.script("api", "teardown", "sleep 0.5; echo stopped")

	res = w.ok(api, "remove", "x")
	wantContains(t, res.stderr, erased)

	// The script writes to the same terminal, so the line must wait for it.
	beforeRemoval, _, shown := strings.Cut(res.stderr, "Removing api ")
	wantEqual(t, shown, true)
	wantContains(t, beforeRemoval, "stopped\n")
}

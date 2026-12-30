package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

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

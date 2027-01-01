package cli_test

import (
	"path/filepath"
	"testing"
)

func TestConfigOpensConfigDirectory(t *testing.T) {
	w := newWorld(t)
	w.env["EDITOR"] = "ls -d"

	// The directory does not exist yet.
	res := w.ok(w.home, "config")
	wantEqual(t, res.stdout, w.config+"\n")

	// The user can repair a file that makes other commands fail.
	settings := filepath.Join(w.config, "config.toml")
	writeFile(t, settings, "unknown = 1\n", 0o644)
	w.fails(1, w.home, "list")

	res = w.ok(w.home, "config")
	wantEqual(t, res.stdout, w.config+"\n")
	wantEqual(t, readFile(t, settings), "unknown = 1\n")
}

func TestConfigWithoutEditorNamesConfigDirectory(t *testing.T) {
	w := newWorld(t)

	res := w.fails(1, w.home, "config")

	wantContains(t, res.stderr, "set $VISUAL or $EDITOR to edit "+w.config)
}

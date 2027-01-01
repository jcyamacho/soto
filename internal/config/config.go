// Package config reads the soto config directory and registers projects in
// it.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Store reads and registers the projects in the config directory.
type Store struct {
	// dir is the config directory.
	dir  string
	home string
	// workspaceRoot is the directory that holds the workspaces of every
	// project that sets no root of its own.
	workspaceRoot string
}

// Open finds the config directory and reads the global settings. The directory
// does not have to exist.
func Open(getenv func(string) string, home string) (*Store, error) {
	dir, err := configDir(getenv, home)
	if err != nil {
		return nil, err
	}

	fileRoot, err := readGlobal(filepath.Join(dir, "config.toml"), home)
	if err != nil {
		return nil, err
	}

	envRoot, err := pathVariable(getenv, "SOTO_WORKSPACE_ROOT", home)
	if err != nil {
		return nil, err
	}

	return &Store{
		dir:           dir,
		home:          home,
		workspaceRoot: cmp.Or(envRoot, fileRoot, filepath.Join(home, "soto")),
	}, nil
}

// CreateDir creates the config directory when it does not exist, and returns its
// path. It does not read the settings files, so it also works when one of them
// is invalid.
func CreateDir(getenv func(string) string, home string) (string, error) {
	dir, err := configDir(getenv, home)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	return dir, nil
}

func configDir(getenv func(string) string, home string) (string, error) {
	dir, err := pathVariable(getenv, "SOTO_CONFIG_DIR", home)
	if err != nil || dir != "" {
		return dir, err
	}

	parent, err := pathVariable(getenv, "XDG_CONFIG_HOME", home)
	if err != nil {
		return "", err
	}

	return filepath.Join(cmp.Or(parent, filepath.Join(home, ".config")), "soto"), nil
}

// pathVariable returns the path that an environment variable sets, or an empty
// string when the variable is not set.
func pathVariable(getenv func(string) string, name, home string) (string, error) {
	value := getenv(name)
	if value == "" {
		return "", nil
	}

	path, err := expandPath(value, home)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}

	return path, nil
}

// readGlobal returns the workspace root that config.toml sets, or an empty
// string when the file does not exist or does not set it.
func readGlobal(file, home string) (string, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	root, err := parseGlobal(data, home)
	if err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}

	return root, nil
}

// parseGlobal returns the workspace root that config.toml sets, or an empty
// string when the file does not set it.
func parseGlobal(data []byte, home string) (string, error) {
	var file struct {
		WorkspaceRoot string `toml:"workspace_root"`
	}

	meta, err := toml.Decode(string(data), &file)
	if err != nil {
		return "", err
	}

	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return "", fmt.Errorf("unknown key %q", unknown[0].String())
	}

	if !meta.IsDefined("workspace_root") {
		return "", nil
	}

	root, err := expandPath(file.WorkspaceRoot, home)
	if err != nil {
		return "", fmt.Errorf("workspace_root: %w", err)
	}

	return root, nil
}

// expandPath returns the absolute path that a setting names.
func expandPath(path, home string) (string, error) {
	switch {
	case path == "~":
		return home, nil
	case strings.HasPrefix(path, "~/"):
		return filepath.Join(home, path[2:]), nil
	case filepath.IsAbs(path):
		return filepath.Clean(path), nil
	}

	return "", fmt.Errorf("path %q must be absolute or start with ~", path)
}

// Tilde shortens a path inside the home directory to the form "~/...", which
// the settings files accept.
func Tilde(path, home string) string {
	if path == home {
		return "~"
	}

	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~/" + rest
	}

	return path
}

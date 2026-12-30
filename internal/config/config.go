// Package config reads the soto config directory and registers projects in
// it.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config is the global configuration.
type Config struct {
	// Dir is the config directory.
	Dir  string
	Home string
	// WorkspaceRoot is the directory that holds the workspaces of every
	// project that sets no root of its own.
	WorkspaceRoot string
}

// Load finds the config directory and reads the global settings.
func Load(getenv func(string) string, home string) (*Config, error) {
	dir, err := configDir(getenv, home)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		Dir:           dir,
		Home:          home,
		WorkspaceRoot: filepath.Join(home, "soto"),
	}

	file := filepath.Join(cfg.Dir, "config.toml")

	data, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	if err == nil {
		root, err := parseGlobal(data, home)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if root != "" {
			cfg.WorkspaceRoot = root
		}
	}

	if value := getenv("SOTO_WORKSPACE_ROOT"); value != "" {
		root, err := expandPath(value, home)
		if err != nil {
			return nil, fmt.Errorf("SOTO_WORKSPACE_ROOT: %w", err)
		}

		cfg.WorkspaceRoot = root
	}

	return cfg, nil
}

func configDir(getenv func(string) string, home string) (string, error) {
	if value := getenv("SOTO_CONFIG_DIR"); value != "" {
		dir, err := expandPath(value, home)
		if err != nil {
			return "", fmt.Errorf("SOTO_CONFIG_DIR: %w", err)
		}

		return dir, nil
	}

	if value := getenv("XDG_CONFIG_HOME"); value != "" {
		dir, err := expandPath(value, home)
		if err != nil {
			return "", fmt.Errorf("XDG_CONFIG_HOME: %w", err)
		}

		return filepath.Join(dir, "soto"), nil
	}

	return filepath.Join(home, ".config", "soto"), nil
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

// Tilde shortens a path inside the home directory to the form "~/...".
func (c *Config) Tilde(path string) string {
	if path == c.Home {
		return "~"
	}

	if rest, ok := strings.CutPrefix(path, c.Home+string(filepath.Separator)); ok {
		return "~/" + rest
	}

	return path
}

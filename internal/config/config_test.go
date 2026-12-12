package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseProjectRules(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{name: "repository", content: `path = "~/code/api"`},
		{name: "repository with options", content: "path = \"/code/api\"\nremote = \"upstream\"\nbase = \"develop\"\nworkspace_root = \"~/work\""},
		{name: "reserved url key", content: "path = \"~/code/api\"\nurl = \"git@example.com:api.git\""},
		{name: "group", content: `members = ["api", "web"]`},
		{name: "path and members", content: "path = \"~/code/api\"\nmembers = [\"web\"]", wantErr: "not both"},
		{name: "neither path nor members", content: `remote = "origin"`, wantErr: "must have path or members"},
		{name: "unknown key", content: "path = \"~/code/api\"\ncolor = \"red\"", wantErr: `unknown key "color"`},
		{name: "no members", content: `members = []`, wantErr: "at least one id"},
		{name: "member twice", content: `members = ["api", "api"]`, wantErr: `"api" twice`},
		{name: "repository key in group", content: "members = [\"api\"]\nbase = \"main\"", wantErr: `key "base" is not allowed in a group project`},
		{name: "url in group", content: "members = [\"api\"]\nurl = \"x\"", wantErr: `key "url" is not allowed in a group project`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := parseProject([]byte(test.content))

			switch {
			case test.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case test.wantErr != "" && (err == nil || !strings.Contains(err.Error(), test.wantErr)):
				t.Fatalf("got error %v, want it to contain %q", err, test.wantErr)
			}
		})
	}
}

func TestLoadFindsConfigDirectory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{name: "default", want: "/home/me/.config/soto"},
		{name: "xdg", env: map[string]string{"XDG_CONFIG_HOME": "/xdg"}, want: "/xdg/soto"},
		{name: "soto wins over xdg", env: map[string]string{"XDG_CONFIG_HOME": "/xdg", "SOTO_CONFIG_DIR": "/soto"}, want: "/soto"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := Load(func(key string) string { return test.env[key] }, "/home/me")
			if err != nil {
				t.Fatal(err)
			}

			if cfg.Dir != test.want {
				t.Errorf("got %s, want %s", cfg.Dir, test.want)
			}
		})
	}
}

func TestLoadWorkspaceRoot(t *testing.T) {
	t.Parallel()

	load := func(t *testing.T, content string, env map[string]string) (*Config, error) {
		t.Helper()

		dir := t.TempDir()
		if content != "" {
			if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		return Load(func(key string) string {
			if key == "SOTO_CONFIG_DIR" {
				return dir
			}

			return env[key]
		}, "/home/me")
	}

	tests := []struct {
		name    string
		content string
		env     map[string]string
		want    string
		wantErr string
	}{
		{name: "default", want: "/home/me/soto"},
		{name: "config file", content: `workspace_root = "~/work"`, want: "/home/me/work"},
		{name: "environment wins", content: `workspace_root = "~/work"`, env: map[string]string{"SOTO_WORKSPACE_ROOT": "/elsewhere"}, want: "/elsewhere"},
		{name: "relative path", content: `workspace_root = "work"`, wantErr: "must be absolute or start with ~"},
		{name: "unknown key", content: `root = "~/work"`, wantErr: `unknown key "root"`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := load(t, test.content, test.env)

			switch {
			case test.wantErr != "":
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("got error %v, want it to contain %q", err, test.wantErr)
				}
			case err != nil:
				t.Fatal(err)
			case cfg.WorkspaceRoot != test.want:
				t.Errorf("got %s, want %s", cfg.WorkspaceRoot, test.want)
			}
		})
	}
}

func TestLoadProjects(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	files := map[string]string{
		"api/project.toml":      "path = \"~/code/api\"\nworkspace_root = \"~/work\"",
		"checkout/project.toml": `members = ["api"]`,
		"nested/project.toml":   `members = ["checkout"]`,
		"orphan/project.toml":   `members = ["nobody"]`,
		"-bad/project.toml":     `path = "~/code/bad"`,
		"relative/project.toml": `path = "code/api"`,
	}

	for name, content := range files {
		path := filepath.Join(dir, "projects", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cfg := &Config{Dir: dir, Home: "/home/me", WorkspaceRoot: "/home/me/soto"}

	projects, err := cfg.LoadProjects()
	if err != nil {
		t.Fatal(err)
	}

	api, _ := projects.Find("api")
	if api.Err != nil || api.Path != "/home/me/code/api" || api.Remote != "origin" || api.WorkspacesDir() != "/home/me/work/api" {
		t.Errorf("unexpected repository project: %+v", api)
	}

	checkout, _ := projects.Find("checkout")
	if checkout.Err != nil || !checkout.IsGroup() || checkout.WorkspacesDir() != "/home/me/soto/checkout" {
		t.Errorf("unexpected group project: %+v", checkout)
	}

	wantErrs := map[string]string{
		"nested":   "must be a repository project",
		"orphan":   "is not a registered project",
		"-bad":     "is not a valid project id",
		"relative": "must be absolute or start with ~",
	}

	for id, want := range wantErrs {
		p, ok := projects.Find(id)
		if !ok || p.Err == nil || !strings.Contains(p.Err.Error(), want) {
			t.Errorf("project %q: got error %v, want it to contain %q", id, p.Err, want)
		}
	}
}

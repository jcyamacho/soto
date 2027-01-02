package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
		{name: "repository key in group", content: "members = [\"api\"]\nbase = \"main\"", wantErr: `key "base" is not allowed in a group project`},
		{name: "empty workspace root", content: "path = \"~/code/api\"\nworkspace_root = \"\"", wantErr: "workspace_root"},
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

func TestOpenFindsConfigDirectory(t *testing.T) {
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

			store, err := Open(func(key string) string { return test.env[key] }, "/home/me")
			if err != nil {
				t.Fatal(err)
			}

			if store.dir != test.want {
				t.Errorf("got %s, want %s", store.dir, test.want)
			}
		})
	}
}

func TestOpenReadsWorkspaceRoot(t *testing.T) {
	t.Parallel()

	open := func(t *testing.T, content string, env map[string]string) (*Store, error) {
		t.Helper()

		dir := t.TempDir()
		if content != "" {
			if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		return Open(func(key string) string {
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

			store, err := open(t, test.content, test.env)

			switch {
			case test.wantErr != "":
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("got error %v, want it to contain %q", err, test.wantErr)
				}
			case err != nil:
				t.Fatal(err)
			case store.workspaceRoot != test.want:
				t.Errorf("got %s, want %s", store.workspaceRoot, test.want)
			}
		})
	}
}

func TestProjects(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	files := map[string]string{
		"api/project.toml":      "path = \"~/code/api\"\nworkspace_root = \"~/work\"",
		"checkout/project.toml": `members = ["api"]`,
		"nested/project.toml":   `members = ["checkout"]`,
		"orphan/project.toml":   `members = ["nobody"]`,
		"twice/project.toml":    `members = ["api", "api"]`,
		"broken/project.toml":   "members = [\"api\", \"relative\"]\nworkspace_root = \"~/work\"",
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

	store := &Store{dir: dir, home: "/home/me", workspaceRoot: "/home/me/soto"}

	projects, err := store.Projects()
	if err != nil {
		t.Fatal(err)
	}

	api, err := projects.Get("api")
	if err != nil {
		t.Fatal(err)
	}

	if api.Group || len(api.Repos) != 1 || api.Repos[0].Path != "/home/me/code/api" || api.WorkspacesDir() != "/home/me/work/api" {
		t.Errorf("unexpected repository project: %+v", api)
	}

	checkout, err := projects.Get("checkout")
	if err != nil {
		t.Fatal(err)
	}

	if !checkout.Group || !slices.Equal(checkout.Repos, api.Repos) || checkout.WorkspacesDir() != "/home/me/soto/checkout" {
		t.Errorf("unexpected group project: %+v", checkout)
	}

	wantInvalid := []struct{ id, workspacesDir, err string }{
		{"-bad", "/home/me/soto/-bad", "is not a valid project id"},
		{"broken", "/home/me/work/broken", `member "relative": ` + filepath.Join(dir, "projects", "relative", "project.toml")},
		{"nested", "/home/me/soto/nested", "must be a repository project"},
		{"orphan", "/home/me/soto/orphan", `project "nobody" is not registered`},
		{"relative", "/home/me/soto/relative", "must be absolute or start with ~"},
		{"twice", "/home/me/soto/twice", `member "api" is listed twice`},
	}

	if len(projects.Invalid) != len(wantInvalid) {
		t.Fatalf("got invalid projects %+v", projects.Invalid)
	}

	for i, want := range wantInvalid {
		got := projects.Invalid[i]
		if got.ID != want.id || got.WorkspacesDir != want.workspacesDir || !strings.Contains(got.Err.Error(), want.err) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
}

func TestAddGroupChecksMembers(t *testing.T) {
	t.Parallel()

	store := &Store{dir: t.TempDir(), home: "/home/me"}

	if _, err := store.AddRepository("api", "/code/api"); err != nil {
		t.Fatal(err)
	}

	for want, members := range map[string][]string{
		`project "nobody" is not registered`: {"api", "nobody"},
		`member "api" is listed twice`:       {"api", "api"},
	} {
		if _, err := store.AddGroup("checkout", members); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got error %v, want it to contain %q", err, want)
		}
	}

	added, err := store.AddGroup("checkout", []string{"api"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.AddGroup("nested", []string{"checkout"}); err == nil || !strings.Contains(err.Error(), "must be a repository project") {
		t.Errorf("got error %v", err)
	}

	projects, err := store.Projects()
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := projects.Get("checkout")
	if err != nil || !reflect.DeepEqual(loaded, added) {
		t.Errorf("got %+v and error %v, want %+v", loaded, err, added)
	}
}

func TestOpenRefusesRelativeConfigDirectory(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"SOTO_CONFIG_DIR", "XDG_CONFIG_HOME"} {
		_, err := Open(func(key string) string {
			if key == name {
				return "relative"
			}

			return ""
		}, "/home/me")

		if err == nil || !strings.Contains(err.Error(), name+`: path "relative" must be absolute`) {
			t.Errorf("%s: got error %v", name, err)
		}
	}
}

func TestAddRepositoryNeverReplacesProject(t *testing.T) {
	t.Parallel()

	store := &Store{dir: t.TempDir(), home: "/home/me"}

	if _, err := store.AddRepository("api", "/code/first"); err != nil {
		t.Fatal(err)
	}

	if _, err := store.AddRepository("api", "/code/second"); !errors.Is(err, ErrExists) {
		t.Fatalf("got error %v, want %v", err, ErrExists)
	}

	projects, err := store.Projects()
	if err != nil {
		t.Fatal(err)
	}

	api, err := projects.Get("api")
	if err != nil {
		t.Fatal(err)
	}

	if path := api.Repos[0].Path; path != "/code/first" {
		t.Errorf("got path %q", path)
	}

	entries, err := os.ReadDir(store.dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 {
		t.Errorf("the config directory contains %v, want only the projects directory", entries)
	}
}

func TestAddRepositoryNeverShowsIncompleteProject(t *testing.T) {
	t.Parallel()

	store := &Store{dir: t.TempDir(), home: "/home/me"}
	const count = 200
	added := make(chan error, 1)

	go func() {
		var err error
		for i := 0; i < count && err == nil; i++ {
			_, err = store.AddRepository(fmt.Sprintf("p%d", i), "/code/api")
		}
		added <- err
	}()

	for {
		projects, err := store.Projects()
		if err != nil {
			t.Fatal(err)
		}

		if len(projects.Invalid) > 0 {
			t.Fatalf("a reader saw an invalid project: %v", projects.Invalid[0].Err)
		}

		select {
		case err := <-added:
			if err != nil {
				t.Fatal(err)
			}

			return
		default:
		}
	}
}

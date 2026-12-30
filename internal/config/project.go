package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/BurntSushi/toml"
)

var (
	// ErrExists reports that a project id is already in use.
	ErrExists = errors.New("project already exists")
	// ErrInvalidID reports a project id that breaks the id rule.
	ErrInvalidID = errors.New("an id contains letters, digits, '.', '_' and '-', and starts with a letter or a digit")
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ValidID reports whether id can be the id of a project.
func ValidID(id string) bool {
	return idPattern.MatchString(id)
}

// Project is a registered project. A repository project has Path. A group
// project has Members.
type Project struct {
	ID string
	// Dir is the directory of the project in the config directory.
	Dir string
	// Path is the source repository of a repository project.
	Path string
	// Remote is the name of the remote that soto fetches from. It is empty
	// when the project does not set it.
	Remote string
	// Base is the branch that new branches start from. It is a branch on the
	// remote, or a local branch when the repository has no remote. It is empty
	// when the project does not set it.
	Base string
	// Members are the ids of the repository projects of a group project.
	Members []string
	// WorkspaceRoot is the directory that holds the workspaces of this
	// project.
	WorkspaceRoot string
	// Err is set when the configuration of the project is invalid.
	Err error
}

// IsGroup reports whether the project is a group project.
func (p Project) IsGroup() bool { return len(p.Members) > 0 }

// File is the path of the project's configuration file.
func (p Project) File() string { return filepath.Join(p.Dir, "project.toml") }

// SetupScript is the path of the setup script of a repository project.
func (p Project) SetupScript() string { return filepath.Join(p.Dir, "setup") }

// FilesDir is the directory whose entries soto links into every workspace of
// a group project.
func (p Project) FilesDir() string { return filepath.Join(p.Dir, "files") }

// WorkspacesDir is the directory that holds the workspaces of the project.
func (p Project) WorkspacesDir() string { return filepath.Join(p.WorkspaceRoot, p.ID) }

// Projects are the registered projects, sorted by id.
type Projects []Project

// Find returns the project with that id.
func (ps Projects) Find(id string) (Project, bool) {
	index := slices.IndexFunc(ps, func(p Project) bool { return p.ID == id })
	if index < 0 {
		return Project{}, false
	}

	return ps[index], true
}

// Get returns the project with that id. It fails when the project is not
// registered or its configuration is invalid.
func (ps Projects) Get(id string) (Project, error) {
	p, ok := ps.Find(id)
	if !ok {
		return Project{}, fmt.Errorf("project %q is not registered", id)
	}

	return p, p.Err
}

// Repositories returns the repository projects that p consists of: p itself,
// or the members of a group project in their configured order.
func (ps Projects) Repositories(p Project) ([]Project, error) {
	if !p.IsGroup() {
		return []Project{p}, nil
	}

	repos := make([]Project, 0, len(p.Members))
	for _, id := range p.Members {
		member, err := ps.Get(id)
		if err != nil {
			return nil, err
		}

		repos = append(repos, member)
	}

	return repos, nil
}

type projectFile struct {
	Path          string   `toml:"path,omitempty"`
	Remote        string   `toml:"remote,omitempty"`
	Base          string   `toml:"base,omitempty"`
	WorkspaceRoot string   `toml:"workspace_root,omitempty"`
	Members       []string `toml:"members,omitempty"`
	URL           string   `toml:"url,omitempty"`
}

// LoadProjects reads every project of the config directory. A project with an
// invalid configuration is part of the result and carries the reason in Err.
func (c *Config) LoadProjects() (Projects, error) {
	entries, err := os.ReadDir(c.ProjectsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var projects Projects
	for _, entry := range entries {
		info, err := os.Stat(filepath.Join(c.ProjectsDir(), entry.Name()))
		if err != nil || !info.IsDir() {
			continue
		}

		projects = append(projects, c.loadProject(entry.Name()))
	}

	for i, p := range projects {
		if p.Err == nil {
			projects[i].Err = checkMembers(projects, p)
		}
	}

	return projects, nil
}

func (c *Config) loadProject(id string) Project {
	p := c.newProject(id)

	if !ValidID(id) {
		p.Err = fmt.Errorf("%s: %q is not a valid project id: %w", p.Dir, id, ErrInvalidID)

		return p
	}

	data, err := os.ReadFile(p.File())
	if err != nil {
		p.Err = err

		return p
	}

	file, err := parseProject(data)
	if err == nil {
		p, err = c.applyFile(p, file)
	}
	if err != nil {
		p.Err = fmt.Errorf("%s: %w", p.File(), err)
	}

	return p
}

func (c *Config) newProject(id string) Project {
	return Project{
		ID:            id,
		Dir:           filepath.Join(c.ProjectsDir(), id),
		WorkspaceRoot: c.WorkspaceRoot,
	}
}

// parseProject decodes a project.toml and checks the rules that concern the
// file alone.
func parseProject(data []byte) (projectFile, error) {
	var file projectFile

	meta, err := toml.Decode(string(data), &file)
	if err != nil {
		return file, err
	}

	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return file, fmt.Errorf("unknown key %q", unknown[0].String())
	}

	hasPath, hasMembers := meta.IsDefined("path"), meta.IsDefined("members")

	switch {
	case hasPath && hasMembers:
		return file, errors.New("a project has path or members, not both")
	case !hasPath && !hasMembers:
		return file, errors.New("a project must have path or members")
	case hasPath:
		return file, nil
	}

	for _, key := range []string{"remote", "base", "url"} {
		if meta.IsDefined(key) {
			return file, fmt.Errorf("key %q is not allowed in a group project", key)
		}
	}

	if len(file.Members) == 0 {
		return file, errors.New("members must contain at least one id")
	}

	seen := map[string]bool{}
	for _, id := range file.Members {
		if seen[id] {
			return file, fmt.Errorf("members contains %q twice", id)
		}
		seen[id] = true
	}

	return file, nil
}

func (c *Config) applyFile(p Project, file projectFile) (Project, error) {
	if file.WorkspaceRoot != "" {
		root, err := expandPath(file.WorkspaceRoot, c.Home)
		if err != nil {
			return p, fmt.Errorf("workspace_root: %w", err)
		}

		p.WorkspaceRoot = root
	}

	if len(file.Members) > 0 {
		p.Members = file.Members

		return p, nil
	}

	path, err := expandPath(file.Path, c.Home)
	if err != nil {
		return p, fmt.Errorf("path: %w", err)
	}

	p.Path = path
	p.Remote = file.Remote
	p.Base = file.Base

	return p, nil
}

func checkMembers(projects Projects, p Project) error {
	for _, id := range p.Members {
		member, ok := projects.Find(id)

		switch {
		case !ok:
			return fmt.Errorf("%s: member %q is not a registered project", p.File(), id)
		case member.IsGroup():
			return fmt.Errorf("%s: member %q is a group project, and a member must be a repository project", p.File(), id)
		}
	}

	return nil
}

// AddRepository registers a repository project. path is the main worktree of
// the repository.
func (c *Config) AddRepository(id, path string) (Project, error) {
	if err := c.writeProject(id, projectFile{Path: c.Tilde(path)}); err != nil {
		return Project{}, err
	}

	p := c.newProject(id)
	p.Path = path

	return p, nil
}

// AddGroup registers a group project. The caller makes sure that every member
// is a repository project.
func (c *Config) AddGroup(id string, members []string) (Project, error) {
	if err := c.writeProject(id, projectFile{Members: members}); err != nil {
		return Project{}, err
	}

	p := c.newProject(id)
	p.Members = members

	return p, nil
}

func (c *Config) writeProject(id string, file projectFile) error {
	if !ValidID(id) {
		return fmt.Errorf("%q is not a valid project id: %w", id, ErrInvalidID)
	}

	var content bytes.Buffer
	if err := toml.NewEncoder(&content).Encode(file); err != nil {
		return err
	}

	if err := os.MkdirAll(c.ProjectsDir(), 0o755); err != nil {
		return err
	}

	p := c.newProject(id)

	// Mkdir fails when the directory exists, so an existing project is never
	// overwritten.
	if err := os.Mkdir(p.Dir, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("project %q: %w", id, ErrExists)
		}

		return err
	}

	return os.WriteFile(p.File(), content.Bytes(), 0o644)
}

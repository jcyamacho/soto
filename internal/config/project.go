package config

import (
	"bytes"
	"cmp"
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

// validID reports whether id can be the id of a project.
func validID(id string) bool {
	return idPattern.MatchString(id)
}

// Repository is the source repository of a repository project. It can also be a
// member of group projects.
type Repository struct {
	// ID is the id of the repository project.
	ID string
	// Dir is the directory of the repository project in the config directory.
	Dir string
	// Path is the main worktree of the repository.
	Path string
	// Remote is the name of the remote that soto fetches from. It is empty
	// when the project does not set it.
	Remote string
	// Base is the branch that new branches start from. It is a branch on the
	// remote, or a local branch when the repository has no remote. It is empty
	// when the project does not set it.
	Base string
}

// File is the path of the configuration file of the repository project.
func (r Repository) File() string { return projectFilePath(r.Dir) }

// SetupScript is the path of the setup script of the repository project.
func (r Repository) SetupScript() string { return filepath.Join(r.Dir, "setup") }

// Project is a registered project with a valid configuration.
type Project struct {
	ID string
	// Dir is the directory of the project in the config directory.
	Dir string
	// WorkspaceRoot is the directory that holds the workspaces of this
	// project.
	WorkspaceRoot string
	// Group is true for a group project.
	Group bool
	// Repos has the only repository of a repository project, or the members of
	// a group project in their configured order.
	Repos []Repository
}

// FilesDir is the directory whose entries soto links into every workspace of
// a group project.
func (p Project) FilesDir() string { return filepath.Join(p.Dir, "files") }

// WorkspacesDir is the directory that holds the workspaces of the project.
func (p Project) WorkspacesDir() string { return filepath.Join(p.WorkspaceRoot, p.ID) }

// InvalidProject is a project directory whose configuration breaks a rule.
type InvalidProject struct {
	ID string
	// WorkspacesDir is the directory that holds the workspaces of the project,
	// as far as soto could read its configuration.
	WorkspacesDir string
	// Err names the file and the rule.
	Err error
}

// Projects are the registered projects. Both lists are sorted by id.
type Projects struct {
	Valid   []Project
	Invalid []InvalidProject
}

// Get returns the project with that id. It fails when the project is not
// registered or its configuration is invalid.
func (ps Projects) Get(id string) (Project, error) {
	for _, p := range ps.Valid {
		if p.ID == id {
			return p, nil
		}
	}

	for _, p := range ps.Invalid {
		if p.ID == id {
			return Project{}, p.Err
		}
	}

	return Project{}, fmt.Errorf("project %q is not registered", id)
}

// members returns the repositories of the repository projects with the given
// ids, in that order.
func (ps Projects) members(ids []string) ([]Repository, error) {
	repos := make([]Repository, 0, len(ids))

	for i, id := range ids {
		p, err := ps.Get(id)

		switch {
		case err != nil:
			return nil, fmt.Errorf("member %q: %w", id, err)
		case p.Group:
			return nil, fmt.Errorf("member %q is a group project, and a member must be a repository project", id)
		case slices.Contains(ids[:i], id):
			return nil, fmt.Errorf("member %q is listed twice", id)
		}

		repos = append(repos, p.Repos...)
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

// projectsDir is the directory that holds one directory for each project.
func (c *Config) projectsDir() string {
	return filepath.Join(c.Dir, "projects")
}

func projectFilePath(dir string) string {
	return filepath.Join(dir, "project.toml")
}

// LoadProjects reads every project of the config directory.
func (c *Config) LoadProjects() (Projects, error) {
	entries, err := os.ReadDir(c.projectsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return Projects{}, nil
	}
	if err != nil {
		return Projects{}, err
	}

	// A group can come before its members, so the groups in read have no
	// repositories yet.
	var read Projects
	memberIDs := map[string][]string{}

	for _, entry := range entries {
		info, err := os.Stat(filepath.Join(c.projectsDir(), entry.Name()))
		if err != nil || !info.IsDir() {
			continue
		}

		p, ids, err := c.readProject(entry.Name())
		if err != nil {
			read.Invalid = append(read.Invalid, invalid(p, err))

			continue
		}

		read.Valid = append(read.Valid, p)
		memberIDs[p.ID] = ids
	}

	projects := Projects{Invalid: read.Invalid}

	for _, p := range read.Valid {
		if p.Group {
			p.Repos, err = read.members(memberIDs[p.ID])
			if err != nil {
				err = fmt.Errorf("%s: %w", projectFilePath(p.Dir), err)
				projects.Invalid = append(projects.Invalid, invalid(p, err))

				continue
			}
		}

		projects.Valid = append(projects.Valid, p)
	}

	slices.SortFunc(projects.Invalid, func(a, b InvalidProject) int { return cmp.Compare(a.ID, b.ID) })

	return projects, nil
}

func invalid(p Project, err error) InvalidProject {
	return InvalidProject{ID: p.ID, WorkspacesDir: p.WorkspacesDir(), Err: err}
}

// readProject reads the configuration of one project. For a group project it
// returns the ids of the members, and the project has no repositories. With an
// error, the project has the settings that soto could read.
func (c *Config) readProject(id string) (p Project, memberIDs []string, err error) {
	p = c.newProject(id)

	if !validID(id) {
		return p, nil, fmt.Errorf("%s: %q is not a valid project id: %w", p.Dir, id, ErrInvalidID)
	}

	data, err := os.ReadFile(projectFilePath(p.Dir))
	if err != nil {
		return p, nil, err
	}

	file, err := parseProject(data)
	if err == nil {
		p, err = c.applyFile(p, file)
	}
	if err != nil {
		return p, nil, fmt.Errorf("%s: %w", projectFilePath(p.Dir), err)
	}

	return p, file.Members, nil
}

func (c *Config) newProject(id string) Project {
	return Project{
		ID:            id,
		Dir:           filepath.Join(c.projectsDir(), id),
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
		p.Group = true

		return p, nil
	}

	path, err := expandPath(file.Path, c.Home)
	if err != nil {
		return p, fmt.Errorf("path: %w", err)
	}

	p.Repos = []Repository{{ID: p.ID, Dir: p.Dir, Path: path, Remote: file.Remote, Base: file.Base}}

	return p, nil
}

// AddRepository registers a repository project. path is the main worktree of
// the repository.
func (c *Config) AddRepository(id, path string) (Project, error) {
	if err := c.writeProject(id, projectFile{Path: c.Tilde(path)}); err != nil {
		return Project{}, err
	}

	p := c.newProject(id)
	p.Repos = []Repository{{ID: id, Dir: p.Dir, Path: path}}

	return p, nil
}

// AddGroup registers a group project. Every member must be the id of a
// registered repository project.
func (c *Config) AddGroup(id string, members []string) (Project, error) {
	projects, err := c.LoadProjects()
	if err != nil {
		return Project{}, err
	}

	repos, err := projects.members(members)
	if err != nil {
		return Project{}, err
	}

	if err := c.writeProject(id, projectFile{Members: members}); err != nil {
		return Project{}, err
	}

	p := c.newProject(id)
	p.Group = true
	p.Repos = repos

	return p, nil
}

// writeProject creates the directory of a project together with its
// configuration file, so no other process sees the directory without the file.
func (c *Config) writeProject(id string, file projectFile) error {
	if !validID(id) {
		return fmt.Errorf("%q is not a valid project id: %w", id, ErrInvalidID)
	}

	var content bytes.Buffer
	if err := toml.NewEncoder(&content).Encode(file); err != nil {
		return err
	}

	if err := os.MkdirAll(c.projectsDir(), 0o755); err != nil {
		return err
	}

	// Every directory in the projects directory is a project, so the temporary
	// one is outside of it.
	temp, err := os.MkdirTemp(c.Dir, ".new-project-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(temp) }()

	staged := filepath.Join(temp, id)

	if err := os.Mkdir(staged, 0o755); err != nil {
		return err
	}

	if err := os.WriteFile(projectFilePath(staged), content.Bytes(), 0o644); err != nil {
		return err
	}

	// Rename fails when the directory exists, so an existing project is never
	// overwritten.
	err = os.Rename(staged, c.newProject(id).Dir)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("project %q: %w", id, ErrExists)
	}

	return err
}

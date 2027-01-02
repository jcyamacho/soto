package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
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
func (r Repository) SetupScript() string { return setupScriptPath(r.Dir) }

// TeardownScript is the path of the teardown script of the repository project.
func (r Repository) TeardownScript() string { return teardownScriptPath(r.Dir) }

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
	// GroupDirs are the directories that hold the workspaces of the group
	// projects with this repository project as a member. It is empty for a group
	// project.
	GroupDirs []string
}

// Repository returns the repository of a repository project. The boolean is
// false for a group project.
func (p Project) Repository() (Repository, bool) {
	if p.Group {
		return Repository{}, false
	}

	return p.Repos[0], true
}

// SetupScript is the path of the setup script of the project. In a repository
// project, it is the setup script of the repository.
func (p Project) SetupScript() string { return setupScriptPath(p.Dir) }

// TeardownScript is the path of the teardown script of the project. In a
// repository project, it is the teardown script of the repository.
func (p Project) TeardownScript() string { return teardownScriptPath(p.Dir) }

// FilesDir is the directory whose entries soto links into every workspace of
// a group project.
func (p Project) FilesDir() string { return filesDirPath(p.Dir) }

// WorkspacesDir is the directory in which soto creates the workspaces of the
// project.
func (p Project) WorkspacesDir() string { return filepath.Join(p.WorkspaceRoot, p.ID) }

// InvalidProjectError reports a project directory whose configuration breaks a
// rule.
type InvalidProjectError struct {
	ID string
	// WorkspacesDir is the directory that holds the workspaces of the project,
	// as far as soto could read its configuration.
	WorkspacesDir string
	// Err names the file and the rule.
	Err error
}

func (e *InvalidProjectError) Error() string { return e.Err.Error() }

func (e *InvalidProjectError) Unwrap() error { return e.Err }

// Projects are the registered projects. Both lists are sorted by id.
type Projects struct {
	Valid   []Project
	Invalid []*InvalidProjectError
}

// Get returns the project with that id. It fails when the project is not
// registered or its configuration is invalid.
func (ps Projects) Get(id string) (Project, error) {
	for _, p := range ps.Valid {
		if p.ID == id {
			return p, nil
		}
	}

	for _, invalid := range ps.Invalid {
		if invalid.ID == id {
			return Project{}, invalid
		}
	}

	return Project{}, notRegisteredError(id)
}

func notRegisteredError(id string) error {
	return fmt.Errorf("project %q is not registered", id)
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
func (s *Store) projectsDir() string {
	return filepath.Join(s.dir, "projects")
}

func projectFilePath(dir string) string {
	return filepath.Join(dir, "project.toml")
}

func setupScriptPath(dir string) string {
	return filepath.Join(dir, "setup")
}

func teardownScriptPath(dir string) string {
	return filepath.Join(dir, "teardown")
}

func filesDirPath(dir string) string {
	return filepath.Join(dir, "files")
}

// definition is the content of one project directory. It names the members of a
// group project only by their ids.
type definition struct {
	id            string
	dir           string
	workspaceRoot string
	// repo is the repository of a repository project.
	repo Repository
	// members are the ids in a group project, and empty in a repository
	// project.
	members []string
}

func (d definition) group() bool { return len(d.members) > 0 }

func (d definition) workspacesDir() string { return filepath.Join(d.workspaceRoot, d.id) }

// project returns the project with its repositories.
func (d definition) project(repos []Repository) Project {
	return Project{ID: d.id, Dir: d.dir, WorkspaceRoot: d.workspaceRoot, Group: d.group(), Repos: repos}
}

func (d definition) invalid(err error) *InvalidProjectError {
	return &InvalidProjectError{ID: d.id, WorkspacesDir: d.workspacesDir(), Err: err}
}

// invalidFile is invalid for a rule about the content of the project file.
func (d definition) invalidFile(err error) *InvalidProjectError {
	return d.invalid(fmt.Errorf("%s: %w", projectFilePath(d.dir), err))
}

// registry has the content of every project directory by project id.
type registry struct {
	definitions map[string]definition
	invalid     map[string]*InvalidProjectError
}

// members returns the repositories of the repository projects with the given
// ids, in that order.
func (r registry) members(ids []string) ([]Repository, error) {
	repos := make([]Repository, 0, len(ids))

	for i, id := range ids {
		if invalid, ok := r.invalid[id]; ok {
			return nil, fmt.Errorf("member %q: %w", id, invalid)
		}

		def, ok := r.definitions[id]

		switch {
		case !ok:
			return nil, fmt.Errorf("member %q: %w", id, notRegisteredError(id))
		case def.group():
			return nil, fmt.Errorf("member %q is a group project, and a member must be a repository project", id)
		case slices.Contains(ids[:i], id):
			return nil, fmt.Errorf("member %q is listed twice", id)
		}

		repos = append(repos, def.repo)
	}

	return repos, nil
}

// groupDirs returns the directories that hold the workspaces of the group
// projects, by the id of each member. A group project with another invalid member
// still owns its workspaces.
func (r registry) groupDirs() map[string][]string {
	dirs := map[string][]string{}

	for _, def := range r.definitions {
		for _, id := range def.members {
			dirs[id] = append(dirs[id], def.workspacesDir())
		}
	}

	return dirs
}

// projects resolves the members of the group projects.
func (r registry) projects() Projects {
	var projects Projects

	groupDirs := r.groupDirs()

	for _, def := range r.definitions {
		if !def.group() {
			p := def.project([]Repository{def.repo})
			p.GroupDirs = groupDirs[def.id]
			projects.Valid = append(projects.Valid, p)

			continue
		}

		repos, err := r.members(def.members)
		if err != nil {
			projects.Invalid = append(projects.Invalid, def.invalidFile(err))

			continue
		}

		projects.Valid = append(projects.Valid, def.project(repos))
	}

	projects.Invalid = slices.AppendSeq(projects.Invalid, maps.Values(r.invalid))

	slices.SortFunc(projects.Valid, func(a, b Project) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(projects.Invalid, func(a, b *InvalidProjectError) int { return cmp.Compare(a.ID, b.ID) })

	return projects
}

// Projects reads every project of the config directory.
func (s *Store) Projects() (Projects, error) {
	reg, err := s.readRegistry()
	if err != nil {
		return Projects{}, err
	}

	return reg.projects(), nil
}

func (s *Store) readRegistry() (registry, error) {
	reg := registry{definitions: map[string]definition{}, invalid: map[string]*InvalidProjectError{}}

	entries, err := os.ReadDir(s.projectsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return reg, nil
	}
	if err != nil {
		return registry{}, err
	}

	for _, entry := range entries {
		id := entry.Name()

		info, err := os.Stat(filepath.Join(s.projectsDir(), id))
		if err != nil || !info.IsDir() {
			continue
		}

		def, invalid := s.readDefinition(id)
		if invalid != nil {
			reg.invalid[id] = invalid

			continue
		}

		reg.definitions[id] = def
	}

	return reg, nil
}

// readDefinition reads one project directory. The error is nil when the content
// follows every rule.
func (s *Store) readDefinition(id string) (definition, *InvalidProjectError) {
	def := s.newDefinition(id)

	if !validID(id) {
		return definition{}, def.invalid(fmt.Errorf("%s: %q is not a valid project id: %w", def.dir, id, ErrInvalidID))
	}

	data, err := os.ReadFile(projectFilePath(def.dir))
	if err != nil {
		return definition{}, def.invalid(err)
	}

	file, err := parseProject(data)
	if err != nil {
		return definition{}, def.invalidFile(err)
	}

	if file.WorkspaceRoot != "" {
		root, err := expandPath(file.WorkspaceRoot, s.home)
		if err != nil {
			return definition{}, def.invalidFile(fmt.Errorf("workspace_root: %w", err))
		}

		def.workspaceRoot = root
	}

	if len(file.Members) > 0 {
		def.members = file.Members

		return def, nil
	}

	path, err := expandPath(file.Path, s.home)
	if err != nil {
		return definition{}, def.invalidFile(fmt.Errorf("path: %w", err))
	}

	def.repo = Repository{ID: id, Dir: def.dir, Path: path, Remote: file.Remote, Base: file.Base}

	return def, nil
}

func (s *Store) newDefinition(id string) definition {
	return definition{id: id, dir: filepath.Join(s.projectsDir(), id), workspaceRoot: s.workspaceRoot}
}

// parseProject decodes a project.toml and checks the rules that concern the
// file alone.
func parseProject(data []byte) (projectFile, error) {
	var file projectFile

	meta, err := toml.Decode(string(data), &file)
	if err != nil {
		return projectFile{}, err
	}

	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return projectFile{}, fmt.Errorf("unknown key %q", unknown[0].String())
	}

	if meta.IsDefined("workspace_root") && file.WorkspaceRoot == "" {
		return projectFile{}, errors.New("workspace_root must not be empty")
	}

	hasPath, hasMembers := meta.IsDefined("path"), meta.IsDefined("members")

	switch {
	case hasPath && hasMembers:
		return projectFile{}, errors.New("a project has path or members, not both")
	case !hasPath && !hasMembers:
		return projectFile{}, errors.New("a project must have path or members")
	case hasPath:
		return file, nil
	}

	for _, key := range []string{"remote", "base", "url"} {
		if meta.IsDefined(key) {
			return projectFile{}, fmt.Errorf("key %q is not allowed in a group project", key)
		}
	}

	if len(file.Members) == 0 {
		return projectFile{}, errors.New("members must contain at least one id")
	}

	return file, nil
}

// AddRepository registers a repository project. path is the main worktree of
// the repository.
func (s *Store) AddRepository(id, path string) (Project, error) {
	if err := s.writeProject(id, projectFile{Path: Tilde(path, s.home)}); err != nil {
		return Project{}, err
	}

	def := s.newDefinition(id)

	return def.project([]Repository{{ID: id, Dir: def.dir, Path: path}}), nil
}

// AddGroup registers a group project. Every member must be the id of a
// registered repository project. The new project has an empty directory for its
// linked files.
func (s *Store) AddGroup(id string, members []string) (Project, error) {
	reg, err := s.readRegistry()
	if err != nil {
		return Project{}, err
	}

	repos, err := reg.members(members)
	if err != nil {
		return Project{}, err
	}

	if err := s.writeProject(id, projectFile{Members: members}); err != nil {
		return Project{}, err
	}

	def := s.newDefinition(id)
	def.members = members

	return def.project(repos), nil
}

// writeProject creates the directory of a project together with its
// configuration file, so no other process sees the directory without the file.
// A group project also gets its directory for linked files.
func (s *Store) writeProject(id string, file projectFile) error {
	if !validID(id) {
		return fmt.Errorf("%q is not a valid project id: %w", id, ErrInvalidID)
	}

	var content bytes.Buffer
	if err := toml.NewEncoder(&content).Encode(file); err != nil {
		return err
	}

	if err := os.MkdirAll(s.projectsDir(), 0o755); err != nil {
		return err
	}

	// Every directory in the projects directory is a project, so the temporary
	// one is outside of it.
	temp, err := os.MkdirTemp(s.dir, ".new-project-")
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

	if len(file.Members) > 0 {
		if err := os.Mkdir(filesDirPath(staged), 0o755); err != nil {
			return err
		}
	}

	// Rename fails when the directory exists, so an existing project is never
	// overwritten.
	err = os.Rename(staged, filepath.Join(s.projectsDir(), id))
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("project %q: %w", id, ErrExists)
	}

	return err
}

// Package workspace creates, finds, and removes workspaces: one branch of one
// project, as one worktree or as a directory with one worktree for each member.
package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

// Manager finds, creates, and removes the workspaces of projects.
type Manager struct {
	// Home is the home directory of the user.
	Home string
	// Environ is the environment of git, in the form of os.Environ. When it is
	// nil, git gets the environment of the process.
	Environ []string
}

func (m Manager) repo(dir string) git.Repo {
	return git.Repo{Dir: dir, Environ: m.Environ}
}

// State is the condition of the worktrees of a workspace.
type State string

const (
	// StateClean is a workspace without changes.
	StateClean State = "clean"
	// StateDirty is a workspace with uncommitted changes or untracked files.
	StateDirty State = "dirty"
	// StateIncomplete is a workspace without a worktree of every repository on
	// its branch.
	StateIncomplete State = "incomplete"
)

// Workspace is one branch of one project on disk.
type Workspace struct {
	Project config.Project
	Branch  string
	Dir     string
	// Members has one entry for each repository of the project.
	Members []Member
}

// Member is the place of one repository in a workspace.
type Member struct {
	Repo config.Repository
	// Dir is where the worktree of the repository belongs.
	Dir string
	// Worktree reports whether a worktree of the repository is at Dir.
	Worktree bool
	// Branch is the branch of that worktree. It is empty when HEAD is
	// detached.
	Branch string
}

func (m Member) on(branch string) bool {
	return m.Worktree && m.Branch == branch
}

// dirMissing reports whether Git still lists the worktree although its
// directory was deleted. Git lists a worktree until it is pruned.
func (m Member) dirMissing() bool {
	return m.Worktree && !isDir(m.Dir)
}

// checkout describes what is checked out in the worktree.
func (m Member) checkout() string {
	if m.Branch == "" {
		return "a detached HEAD"
	}

	return fmt.Sprintf("branch %q", m.Branch)
}

func deletedDirError(dir string, repo config.Repository) error {
	return fmt.Errorf("the worktree %s is registered in Git but its directory is missing; run: git -C %s worktree prune", dir, repo.Path)
}

// dirName is the directory name of a branch inside the workspaces of a
// project.
func dirName(branch string) string {
	return strings.ReplaceAll(branch, "/", "-")
}

// workspaceDir is the workspace directory of a branch of a project.
func workspaceDir(p config.Project, branch string) string {
	return filepath.Join(p.WorkspacesDir(), dirName(branch))
}

// memberDir is the directory of the worktree of repo in the workspace directory
// dir.
func memberDir(p config.Project, dir string, repo config.Repository) string {
	if !p.Group {
		return dir
	}

	return filepath.Join(dir, repo.ID)
}

// canonical resolves symbolic links in path, also when the last elements of
// path do not exist.
func canonical(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}

	parent := filepath.Dir(path)
	if parent == path {
		return path
	}

	return filepath.Join(canonical(parent), filepath.Base(path))
}

func samePath(a, b string) bool {
	return canonical(a) == canonical(b)
}

// contains reports whether path is dir or is below dir.
func contains(dir, path string) bool {
	rel, err := filepath.Rel(canonical(dir), canonical(path))

	return err == nil && filepath.IsLocal(rel)
}

func isDir(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

// scanner reads the worktrees of each repository once.
type scanner struct {
	manager Manager
	// worktrees maps a repository project id to its worktrees by canonical
	// path.
	worktrees map[string]map[string]git.Worktree
}

func (m Manager) newScanner() *scanner {
	return &scanner{manager: m, worktrees: map[string]map[string]git.Worktree{}}
}

func (s *scanner) repoWorktrees(ctx context.Context, repo config.Repository) (map[string]git.Worktree, error) {
	if cached, ok := s.worktrees[repo.ID]; ok {
		return cached, nil
	}

	byPath := map[string]git.Worktree{}

	// A source repository that no longer exists has no worktrees.
	if _, err := os.Stat(repo.Path); !errors.Is(err, fs.ErrNotExist) {
		worktrees, err := s.manager.repo(repo.Path).Worktrees(ctx)
		if err != nil {
			return nil, err
		}

		for _, worktree := range worktrees {
			byPath[canonical(worktree.Path)] = worktree
		}
	}

	s.worktrees[repo.ID] = byPath

	return byPath, nil
}

func (s *scanner) members(ctx context.Context, p config.Project, dir string) ([]Member, error) {
	members := make([]Member, 0, len(p.Repos))

	for _, repo := range p.Repos {
		worktrees, err := s.repoWorktrees(ctx, repo)
		if err != nil {
			return nil, err
		}

		member := Member{Repo: repo, Dir: memberDir(p, dir, repo)}

		if worktree, ok := worktrees[canonical(member.Dir)]; ok {
			member.Worktree = true
			member.Branch = worktree.Branch
		}

		members = append(members, member)
	}

	return members, nil
}

// Find looks for the workspace of a branch at the directory that the layout
// gives it. The workspace exists when a worktree there is on the branch
// according to Git. Otherwise the error is a NotFoundError.
func (m Manager) Find(ctx context.Context, p config.Project, branch string) (Workspace, error) {
	ws := Workspace{Project: p, Branch: branch, Dir: workspaceDir(p, branch)}
	if !isDir(ws.Dir) {
		return Workspace{}, &NotFoundError{ProjectID: p.ID, Branch: branch}
	}

	members, err := m.newScanner().members(ctx, p, ws.Dir)
	if err != nil {
		return Workspace{}, err
	}

	if !slices.ContainsFunc(members, func(m Member) bool { return m.on(branch) }) {
		return Workspace{}, &NotFoundError{ProjectID: p.ID, Branch: branch}
	}

	ws.Members = members

	return ws, nil
}

// List returns the workspaces of the projects, sorted by project and
// then by branch. It reads the branch of each workspace from Git and ignores
// directories that are not workspaces.
func (m Manager) List(ctx context.Context, projects []config.Project) ([]Workspace, error) {
	var workspaces []Workspace
	scan := m.newScanner()

	for _, p := range projects {
		entries, err := os.ReadDir(p.WorkspacesDir())
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}

		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}

			dir := filepath.Join(p.WorkspacesDir(), entry.Name())

			members, err := scan.members(ctx, p, dir)
			if err != nil {
				return nil, err
			}

			// Find computes the directory from the branch name, so a worktree
			// in a directory with another name is not a workspace.
			branch := firstBranch(members)
			if branch == "" || dirName(branch) != entry.Name() {
				continue
			}

			workspaces = append(workspaces, Workspace{Project: p, Branch: branch, Dir: dir, Members: members})
		}
	}

	slices.SortFunc(workspaces, func(a, b Workspace) int {
		return cmp.Or(cmp.Compare(a.Project.ID, b.Project.ID), cmp.Compare(a.Branch, b.Branch))
	})

	return workspaces, nil
}

func firstBranch(members []Member) string {
	for _, member := range members {
		if member.Worktree && member.Branch != "" {
			return member.Branch
		}
	}

	return ""
}

// State reads the condition of a workspace.
func (m Manager) State(ctx context.Context, ws Workspace) (State, error) {
	for _, member := range ws.Members {
		if !member.on(ws.Branch) || member.dirMissing() {
			return StateIncomplete, nil
		}
	}

	for _, member := range ws.Members {
		dirty, err := m.repo(member.Dir).IsDirty(ctx)
		if err != nil {
			return "", err
		}

		if dirty {
			return StateDirty, nil
		}
	}

	return StateClean, nil
}

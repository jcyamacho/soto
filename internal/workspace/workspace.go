// Package workspace creates, finds, and removes workspaces: one branch of one
// project, as one worktree or as a directory with one worktree for each member.
package workspace

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

// Workspace states for the list.
const (
	StateClean      = "clean"
	StateDirty      = "dirty"
	StateIncomplete = "incomplete"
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
	Repo config.Project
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

// DirName is the directory name of a branch inside the workspaces of a
// project.
func DirName(branch string) string {
	return strings.ReplaceAll(branch, "/", "-")
}

// Dir is the workspace directory of a branch of a project.
func Dir(p config.Project, branch string) string {
	return filepath.Join(p.WorkspacesDir(), DirName(branch))
}

func memberDir(p config.Project, workspaceDir string, repo config.Project) string {
	if !p.IsGroup() {
		return workspaceDir
	}

	return filepath.Join(workspaceDir, repo.ID)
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
	dir, path = canonical(dir), canonical(path)

	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

func isDir(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

// scanner reads the worktrees of each repository once.
type scanner struct {
	// worktrees maps a repository project id to its worktrees by canonical
	// path.
	worktrees map[string]map[string]git.Worktree
}

func newScanner() *scanner {
	return &scanner{worktrees: map[string]map[string]git.Worktree{}}
}

func (s *scanner) repoWorktrees(ctx context.Context, repo config.Project) (map[string]git.Worktree, error) {
	if cached, ok := s.worktrees[repo.ID]; ok {
		return cached, nil
	}

	byPath := map[string]git.Worktree{}

	// A source repository that no longer exists has no worktrees.
	if _, err := os.Stat(repo.Path); !errors.Is(err, fs.ErrNotExist) {
		worktrees, err := git.Repo{Dir: repo.Path}.Worktrees(ctx)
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

func (s *scanner) members(ctx context.Context, p config.Project, repos []config.Project, dir string) ([]Member, error) {
	members := make([]Member, 0, len(repos))

	for _, repo := range repos {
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
// according to Git.
func Find(ctx context.Context, projects config.Projects, p config.Project, branch string) (Workspace, bool, error) {
	repos, err := projects.Repositories(p)
	if err != nil {
		return Workspace{}, false, err
	}

	ws := Workspace{Project: p, Branch: branch, Dir: Dir(p, branch)}
	if !isDir(ws.Dir) {
		return ws, false, nil
	}

	ws.Members, err = newScanner().members(ctx, p, repos, ws.Dir)
	if err != nil {
		return Workspace{}, false, err
	}

	found := slices.ContainsFunc(ws.Members, func(m Member) bool { return m.on(branch) })

	return ws, found, nil
}

// List returns the workspaces of the selected projects, sorted by project and
// then by branch. It reads the branch of each workspace from Git and ignores
// directories that are not workspaces.
func List(ctx context.Context, projects config.Projects, selected []config.Project) ([]Workspace, error) {
	var workspaces []Workspace
	scan := newScanner()

	for _, p := range selected {
		repos, err := projects.Repositories(p)
		if err != nil {
			return nil, err
		}

		entries, err := os.ReadDir(p.WorkspacesDir())
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}

		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}

			dir := filepath.Join(p.WorkspacesDir(), entry.Name())

			members, err := scan.members(ctx, p, repos, dir)
			if err != nil {
				return nil, err
			}

			// Find computes the directory from the branch name, so a worktree
			// in a directory with another name is not a workspace.
			branch := firstBranch(members)
			if branch == "" || DirName(branch) != entry.Name() {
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

// State reports whether the workspace misses a member worktree, has changes,
// or is clean.
func (w Workspace) State(ctx context.Context) (string, error) {
	for _, member := range w.Members {
		if !member.on(w.Branch) {
			return StateIncomplete, nil
		}
	}

	for _, member := range w.Members {
		dirty, err := git.Repo{Dir: member.Dir}.IsDirty(ctx)
		if err != nil {
			return "", err
		}

		if dirty {
			return StateDirty, nil
		}
	}

	return StateClean, nil
}

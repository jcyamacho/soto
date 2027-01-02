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

// Workspace is one branch of one project on disk.
type Workspace struct {
	Project config.Project
	Branch  string
	Dir     string
	// Members has one entry for each repository of the project.
	Members []Member
}

// WorktreeState is what Git and the disk have at the place of a member.
type WorktreeState int

const (
	// WorktreeAbsent is a place where Git lists no worktree.
	WorktreeAbsent WorktreeState = iota + 1
	// WorktreeDeleted is a worktree that Git still lists although its directory
	// was deleted. Git lists a worktree until it is pruned.
	WorktreeDeleted
	// WorktreePresent is a worktree that Git lists and that is on disk.
	WorktreePresent
)

// Member is the place of one repository in a workspace.
type Member struct {
	Repo config.Repository
	// Dir is where the worktree of the repository belongs.
	Dir string
	// Worktree is the state of the worktree of the repository at Dir.
	Worktree WorktreeState
	// Branch is the branch of that worktree. It is empty when HEAD is detached
	// or when Git lists no worktree.
	Branch string
}

func (m Member) on(branch string) bool {
	return m.Worktree != WorktreeAbsent && m.Branch == branch
}

// dirName is the name of the workspace directory of a branch of a project. It
// contains the project id because many tools identify a directory only by its
// name.
func dirName(p config.Project, branch string) string {
	return p.ID + "-" + strings.ReplaceAll(branch, "/", "-")
}

// workspaceDir is the workspace directory of a branch of a project.
func workspaceDir(p config.Project, branch string) string {
	return filepath.Join(p.WorkspacesDir(), dirName(p, branch))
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

// samePath reports whether a and b name the same place, which does not have to
// exist.
func samePath(a, b string) bool {
	return sameCanonical(canonical(a), canonical(b))
}

// sameCanonical is samePath for two canonical paths. Paths with different text
// can name the same directory, because the file system can ignore the case of
// letters. Only the system can tell, so the text decides only for the last
// elements that do not exist.
func sameCanonical(a, b string) bool {
	if a == b {
		return true
	}

	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)

	if errA == nil && errB == nil {
		return os.SameFile(infoA, infoB)
	}

	if errA == nil || errB == nil || filepath.Base(a) != filepath.Base(b) {
		return false
	}

	return sameCanonical(filepath.Dir(a), filepath.Dir(b))
}

// contains reports whether path is dir or is below dir.
func contains(dir, path string) bool {
	dir, path = canonical(dir), canonical(path)

	for !sameCanonical(dir, path) {
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}

		path = parent
	}

	return true
}

func isDir(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

// scanner reads the worktrees of each repository once.
type scanner struct {
	manager Manager
	// worktrees maps a repository project id to its worktrees, which have
	// canonical paths.
	worktrees map[string][]git.Worktree
}

func (m Manager) newScanner() *scanner {
	return &scanner{manager: m, worktrees: map[string][]git.Worktree{}}
}

func (s *scanner) repoWorktrees(ctx context.Context, repo config.Repository) ([]git.Worktree, error) {
	if cached, ok := s.worktrees[repo.ID]; ok {
		return cached, nil
	}

	var worktrees []git.Worktree

	// A source repository that no longer exists has no worktrees.
	if _, err := os.Stat(repo.Path); !errors.Is(err, fs.ErrNotExist) {
		worktrees, err = s.manager.repo(repo.Path).Worktrees(ctx)
		if err != nil {
			return nil, fmt.Errorf("cannot read the repository %s: %w", repo.Path, err)
		}

		for i := range worktrees {
			worktrees[i].Path = canonical(worktrees[i].Path)
		}
	}

	s.worktrees[repo.ID] = worktrees

	return worktrees, nil
}

func (s *scanner) members(ctx context.Context, p config.Project, dir string) ([]Member, error) {
	members := make([]Member, 0, len(p.Repos))

	for _, repo := range p.Repos {
		worktrees, err := s.repoWorktrees(ctx, repo)
		if err != nil {
			return nil, err
		}

		place := memberDir(p, dir, repo)
		worktree, listed := worktreeAt(worktrees, place)

		members = append(members, Member{
			Repo:     repo,
			Dir:      place,
			Worktree: worktreeState(listed, isDir(place)),
			Branch:   worktree.Branch,
		})
	}

	return members, nil
}

// worktreeAt returns the worktree at dir. The worktrees have canonical paths.
func worktreeAt(worktrees []git.Worktree, dir string) (git.Worktree, bool) {
	dir = canonical(dir)

	i := slices.IndexFunc(worktrees, func(w git.Worktree) bool { return sameCanonical(w.Path, dir) })
	if i < 0 {
		return git.Worktree{}, false
	}

	return worktrees[i], true
}

func worktreeState(listed, onDisk bool) WorktreeState {
	switch {
	case !listed:
		return WorktreeAbsent
	case !onDisk:
		return WorktreeDeleted
	}

	return WorktreePresent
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

// List returns the workspaces of the projects, sorted by project and then by
// branch. It reads the branch of each workspace from Git and ignores directories
// that are not workspaces. The error joins one error for each project that List
// cannot read. The workspaces of the other projects are returned also then.
func (m Manager) List(ctx context.Context, projects []config.Project) ([]Workspace, error) {
	var workspaces []Workspace
	var errs []error

	scan := m.newScanner()

	for _, p := range projects {
		found, err := scan.workspaces(ctx, p)
		if err != nil {
			errs = append(errs, fmt.Errorf("project %q: %w", p.ID, err))

			continue
		}

		workspaces = append(workspaces, found...)
	}

	slices.SortFunc(workspaces, func(a, b Workspace) int {
		return cmp.Or(cmp.Compare(a.Project.ID, b.Project.ID), cmp.Compare(a.Branch, b.Branch))
	})

	return workspaces, errors.Join(errs...)
}

func (s *scanner) workspaces(ctx context.Context, p config.Project) ([]Workspace, error) {
	entries, err := os.ReadDir(p.WorkspacesDir())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	var workspaces []Workspace

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		dir := filepath.Join(p.WorkspacesDir(), entry.Name())

		members, err := s.members(ctx, p, dir)
		if err != nil {
			return nil, err
		}

		branch := workspaceBranch(p, members, entry.Name())
		if branch == "" {
			continue
		}

		workspaces = append(workspaces, Workspace{Project: p, Branch: branch, Dir: dir, Members: members})
	}

	return workspaces, nil
}

// workspaceBranch returns the branch of the workspace in the directory name, or
// an empty string when the directory is not a workspace. Find computes the
// directory from the branch, so only a worktree on a branch with that directory
// name makes a workspace.
func workspaceBranch(p config.Project, members []Member, name string) string {
	for _, member := range members {
		if member.Branch != "" && dirName(p, member.Branch) == name {
			return member.Branch
		}
	}

	return ""
}

// State is the condition of the worktrees of a workspace.
type State int

const (
	// StateClean is a workspace without uncommitted changes that is not merged.
	StateClean State = iota + 1
	// StateMerged is a workspace without uncommitted changes whose work is in
	// the base branch of every repository, as far as Git knows locally.
	StateMerged
	// StateDirty is a workspace with uncommitted changes or untracked files.
	StateDirty
	// StateIncomplete is a workspace without a worktree of every repository on
	// its branch.
	StateIncomplete
	// StateUnreadable is a workspace with a worktree that Git cannot read.
	StateUnreadable
)

// Status is a workspace together with its condition.
type Status struct {
	Workspace Workspace
	State     State
	// Err is the reason of StateUnreadable, or the reason why soto cannot tell
	// whether a workspace with StateClean is merged. Otherwise it is nil.
	Err error
}

// Statuses reads the condition of every workspace, in the order of workspaces.
func (m Manager) Statuses(ctx context.Context, workspaces []Workspace) []Status {
	bases := m.recordedBases(ctx, workspaces)

	return mapParallel(workspaces, func(ws Workspace) Status {
		state, err := m.state(ctx, ws, bases)

		return Status{Workspace: ws, State: state, Err: err}
	})
}

// state reads the condition of a workspace. The error is the one of Status.Err.
func (m Manager) state(ctx context.Context, ws Workspace, bases map[string]baseResult) (State, error) {
	for _, member := range ws.Members {
		if member.Worktree != WorktreePresent || !member.on(ws.Branch) {
			return StateIncomplete, nil
		}
	}

	for _, member := range ws.Members {
		dirty, err := m.repo(member.Dir).IsDirty(ctx)
		if err != nil {
			return StateUnreadable, fmt.Errorf("cannot read the worktree %s: %w", member.Dir, err)
		}

		if dirty {
			return StateDirty, nil
		}
	}

	merged, err := m.isMerged(ctx, ws, bases)
	if err != nil {
		return StateClean, fmt.Errorf("cannot tell whether the workspace %s is merged: %w", ws.Dir, err)
	}

	if merged {
		return StateMerged, nil
	}

	return StateClean, nil
}

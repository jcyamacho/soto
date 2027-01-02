// Package workspace creates, finds, and removes workspaces: one branch of one
// project, as one worktree or as a directory with one worktree for each member.
// A worktree of a repository project is a workspace whoever created it.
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

// hasMemberAt reports whether path is the place of a member of the workspace.
func (w Workspace) hasMemberAt(path string) bool {
	return slices.ContainsFunc(w.Members, func(m Member) bool { return samePath(m.Dir, path) })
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
	// Locked is true when the user or a tool locked that worktree in Git.
	// LockReason is empty when the lock has no reason.
	Locked     bool
	LockReason string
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

// workspaceDir is the directory in which soto creates the workspace of a branch of
// a project.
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

// scannedRepo has the worktrees of a repository, with canonical paths, or the
// reason why Git cannot read them.
type scannedRepo struct {
	worktrees []git.Worktree
	err       error
}

// scan has the worktrees of repositories by the id of their repository project.
type scan map[string]scannedRepo

// scan reads the worktrees of every repository of the projects once. Many
// projects can share a repository.
func (m Manager) scan(ctx context.Context, projects []config.Project) scan {
	var repos []config.Repository
	scanned := scan{}

	for _, p := range projects {
		for _, repo := range p.Repos {
			if _, seen := scanned[repo.ID]; !seen {
				scanned[repo.ID] = scannedRepo{}
				repos = append(repos, repo)
			}
		}
	}

	results := mapParallel(repos, func(repo config.Repository) scannedRepo {
		worktrees, err := m.worktrees(ctx, repo)

		return scannedRepo{worktrees: worktrees, err: err}
	})

	for i, repo := range repos {
		scanned[repo.ID] = results[i]
	}

	return scanned
}

// worktrees lists the worktrees of a repository, with canonical paths. A source
// repository that no longer exists has none.
func (m Manager) worktrees(ctx context.Context, repo config.Repository) ([]git.Worktree, error) {
	if _, err := os.Stat(repo.Path); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	worktrees, err := m.repo(repo.Path).Worktrees(ctx)
	if err != nil {
		return nil, fmt.Errorf("cannot read the repository %s: %w", repo.Path, err)
	}

	for i := range worktrees {
		worktrees[i].Path = canonical(worktrees[i].Path)
	}

	return worktrees, nil
}

// groupMembers returns the members of the workspace of a group project in the
// directory dir.
func (s scan) groupMembers(p config.Project, dir string) ([]Member, error) {
	members := make([]Member, 0, len(p.Repos))

	for _, repo := range p.Repos {
		scanned := s[repo.ID]
		if scanned.err != nil {
			return nil, scanned.err
		}

		place := memberDir(p, dir, repo)

		worktree, listed := worktreeAt(scanned.worktrees, place)
		if !listed {
			members = append(members, Member{Repo: repo, Dir: place, Worktree: WorktreeAbsent})

			continue
		}

		members = append(members, newMember(repo, place, worktree))
	}

	return members, nil
}

// newMember returns the member for a worktree that Git lists at dir.
func newMember(repo config.Repository, dir string, worktree git.Worktree) Member {
	state := WorktreeDeleted
	if isDir(dir) {
		state = WorktreePresent
	}

	return Member{
		Repo:       repo,
		Dir:        dir,
		Worktree:   state,
		Branch:     worktree.Branch,
		Locked:     worktree.Locked,
		LockReason: worktree.LockReason,
	}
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

// repositoryWorkspaces returns the workspaces of a repository project. worktrees
// has every worktree of its repository, with the main worktree first.
func (m Manager) repositoryWorkspaces(p config.Project, worktrees []git.Worktree) []Workspace {
	if len(worktrees) == 0 {
		return nil
	}

	repo := p.Repos[0]

	var workspaces []Workspace

	for _, worktree := range worktrees[1:] {
		// A project whose path is not the main worktree is not valid, but its path
		// must not look like a workspace that remove can delete.
		if worktree.Branch == "" || inGroupWorkspace(p, worktree.Path) || samePath(worktree.Path, repo.Path) {
			continue
		}

		dir := m.knownPath(p, worktree.Path)
		member := newMember(repo, dir, worktree)
		workspaces = append(workspaces, Workspace{Project: p, Branch: worktree.Branch, Dir: dir, Members: []Member{member}})
	}

	return workspaces
}

// inGroupWorkspace reports whether path is the place of a member worktree of p in
// a workspace of a group project.
func inGroupWorkspace(p config.Project, path string) bool {
	if filepath.Base(path) != p.ID {
		return false
	}

	groupDir := filepath.Dir(filepath.Dir(path))

	return slices.ContainsFunc(p.GroupDirs, func(dir string) bool { return samePath(dir, groupDir) })
}

// knownPath rewrites the path of a worktree of p, which Git reports with resolved
// symbolic links, so that it starts with a directory as the user knows it.
func (m Manager) knownPath(p config.Project, path string) string {
	if known, ok := rebase(p.WorkspacesDir(), path); ok {
		return known
	}

	return underHome(m.Home, path)
}

// workspaceOn returns the workspace of a branch of p. The error is a NotFoundError
// when there is none, and an AmbiguousBranchError when Git was forced to check out
// the branch in several worktrees.
func workspaceOn(p config.Project, workspaces []Workspace, branch string) (Workspace, error) {
	var found []Workspace
	for _, ws := range workspaces {
		if ws.Branch == branch {
			found = append(found, ws)
		}
	}

	switch len(found) {
	case 0:
		return Workspace{}, &NotFoundError{ProjectID: p.ID, Branch: branch}
	case 1:
		return found[0], nil
	}

	dirs := make([]string, 0, len(found))
	for _, ws := range found {
		dirs = append(dirs, ws.Dir)
	}

	return Workspace{}, &AmbiguousBranchError{Branch: branch, Dirs: dirs}
}

// Find looks for the workspace of a branch. In a repository project, it is the
// worktree on the branch. In a group project, it is the directory that the layout
// gives the branch, when a worktree there is on the branch according to Git. The
// error is a NotFoundError when there is no workspace, and an
// AmbiguousBranchError when there are several.
func (m Manager) Find(ctx context.Context, p config.Project, branch string) (Workspace, error) {
	scanned := m.scan(ctx, []config.Project{p})

	if !p.Group {
		workspaces, err := m.workspaces(scanned, p)
		if err != nil {
			return Workspace{}, err
		}

		return workspaceOn(p, workspaces, branch)
	}

	ws := Workspace{Project: p, Branch: branch, Dir: workspaceDir(p, branch)}
	if !isDir(ws.Dir) {
		return Workspace{}, &NotFoundError{ProjectID: p.ID, Branch: branch}
	}

	members, err := scanned.groupMembers(p, ws.Dir)
	if err != nil {
		return Workspace{}, err
	}

	if !slices.ContainsFunc(members, func(m Member) bool { return m.on(branch) }) {
		return Workspace{}, &NotFoundError{ProjectID: p.ID, Branch: branch}
	}

	ws.Members = members

	return ws, nil
}

// CheckDir returns a DeletedDirError when Git lists the workspace although its
// directory was deleted.
func (w Workspace) CheckDir() error {
	if isDir(w.Dir) {
		return nil
	}

	return &DeletedDirError{Dir: w.Dir, RepoPath: w.Members[0].Repo.Path}
}

// List returns the workspaces of the projects, sorted by project and then by
// branch. The error joins one error for each project that List cannot read. The
// workspaces of the other projects are returned also then.
func (m Manager) List(ctx context.Context, projects []config.Project) ([]Workspace, error) {
	var workspaces []Workspace
	var errs []error

	scanned := m.scan(ctx, projects)

	for _, p := range projects {
		found, err := m.workspaces(scanned, p)
		if err != nil {
			errs = append(errs, fmt.Errorf("project %q: %w", p.ID, err))

			continue
		}

		workspaces = append(workspaces, found...)
	}

	slices.SortFunc(workspaces, func(a, b Workspace) int {
		return cmp.Or(cmp.Compare(a.Project.ID, b.Project.ID), cmp.Compare(a.Branch, b.Branch), cmp.Compare(a.Dir, b.Dir))
	})

	return workspaces, errors.Join(errs...)
}

// workspaces returns the workspaces of one project, whose repositories are in
// scanned.
func (m Manager) workspaces(scanned scan, p config.Project) ([]Workspace, error) {
	if p.Group {
		return scanned.groupWorkspaces(p)
	}

	repo := scanned[p.ID]
	if repo.err != nil {
		return nil, repo.err
	}

	return m.repositoryWorkspaces(p, repo.worktrees), nil
}

// groupWorkspaces returns the workspaces of a group project. It ignores
// directories that are not workspaces.
func (s scan) groupWorkspaces(p config.Project) ([]Workspace, error) {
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

		members, err := s.groupMembers(p, dir)
		if err != nil {
			return nil, err
		}

		branch := groupBranch(p, members, entry.Name())
		if branch == "" {
			continue
		}

		workspaces = append(workspaces, Workspace{Project: p, Branch: branch, Dir: dir, Members: members})
	}

	return workspaces, nil
}

// groupBranch returns the branch of the group workspace in the directory name, or
// an empty string when the directory is not a workspace. Find computes the
// directory from the branch, so only a worktree on a branch with that directory
// name makes a workspace.
func groupBranch(p config.Project, members []Member, name string) string {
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

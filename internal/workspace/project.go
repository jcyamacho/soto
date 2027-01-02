package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

// SelectProject picks the project that a command acts on. The id from the
// command line wins. Otherwise the project comes from dir: first as a directory
// inside a workspace, then as a directory inside a source repository or one of
// its worktrees. The error is ErrNoProject when nothing selects a project.
func (m Manager) SelectProject(ctx context.Context, projects config.Projects, id, dir string) (config.Project, error) {
	if id == "" {
		id = workspaceOwner(projects, dir)
	}

	if id != "" {
		return projects.Get(id)
	}

	return m.projectOfRepository(ctx, projects, dir)
}

// workspaceOwner returns the id of the project whose workspaces contain dir, or
// an empty id. The project can be invalid, so that the command fails with the
// reason.
func workspaceOwner(projects config.Projects, dir string) string {
	type candidate struct{ id, workspacesDir string }

	var candidates []candidate
	for _, p := range projects.Valid {
		candidates = append(candidates, candidate{id: p.ID, workspacesDir: p.WorkspacesDir()})
	}
	for _, p := range projects.Invalid {
		candidates = append(candidates, candidate{id: p.ID, workspacesDir: p.WorkspacesDir})
	}

	var owner candidate

	// Workspace roots can be nested, so the deepest directory wins.
	for _, c := range candidates {
		if contains(c.workspacesDir, dir) && (owner.id == "" || contains(owner.workspacesDir, c.workspacesDir)) {
			owner = c
		}
	}

	return owner.id
}

// projectOfRepository returns the repository project whose repository contains
// dir.
func (m Manager) projectOfRepository(ctx context.Context, projects config.Projects, dir string) (config.Project, error) {
	common, err := m.repo(dir).CommonDir(ctx)
	if errors.Is(err, git.ErrNotRepository) {
		return config.Project{}, ErrNoProject
	}
	if err != nil {
		return config.Project{}, err
	}

	for _, p := range projects.Valid {
		repo, ok := p.Repository()
		if !ok {
			continue
		}

		if source, ok := m.sourceCommonDir(ctx, repo.Path); ok && samePath(source, common) {
			return p, nil
		}
	}

	return config.Project{}, ErrNoProject
}

// sourceCommonDir returns the common directory of the repository at path. The
// boolean is false when soto cannot read it, for example because the repository
// was deleted.
func (m Manager) sourceCommonDir(ctx context.Context, path string) (string, bool) {
	gitDir := filepath.Join(path, ".git")

	info, err := os.Lstat(gitDir)
	if err != nil {
		return "", false
	}

	// In the usual layout the .git directory is the common directory, so soto
	// does not need to run git for every project.
	if info.IsDir() {
		return gitDir, true
	}

	common, err := m.repo(path).CommonDir(ctx)

	return common, err == nil
}

// AddRepository registers the repository that contains dir as a repository
// project. When id is empty, the id is the name of the directory of the main
// worktree. The error matches ErrNotRepository when dir is not inside a
// repository.
func (m Manager) AddRepository(ctx context.Context, store *config.Store, id, dir string) (config.Project, error) {
	path, err := m.mainWorktree(ctx, dir)
	if err != nil {
		return config.Project{}, err
	}

	return store.AddRepository(cmp.Or(id, filepath.Base(path)), path)
}

// SelectOrAddProject picks the project like SelectProject, and registers the
// repository that contains dir when no project has it. The boolean reports
// whether it registered the project.
func (m Manager) SelectOrAddProject(ctx context.Context, store *config.Store, id, dir string) (config.Project, bool, error) {
	projects, err := store.Projects()
	if err != nil {
		return config.Project{}, false, err
	}

	p, err := m.SelectProject(ctx, projects, id, dir)
	if !errors.Is(err, ErrNoProject) {
		return p, false, err
	}

	path, err := m.mainWorktree(ctx, dir)
	if err != nil {
		return config.Project{}, false, err
	}

	name := filepath.Base(path)

	p, err = store.AddRepository(name, path)

	switch {
	case err == nil:
		return p, true, nil
	case errors.Is(err, config.ErrExists):
		if p, ok := repositoryProject(store, name, path); ok {
			return p, false, nil
		}

		return config.Project{}, false, &RegisterError{Path: path, Err: err}
	case errors.Is(err, config.ErrInvalidID):
		return config.Project{}, false, &RegisterError{Path: path, Err: err}
	}

	return config.Project{}, false, err
}

// repositoryProject returns the project with that id when it is the project of
// the repository at path. Another soto process can register it after this
// process read the projects.
func repositoryProject(store *config.Store, id, path string) (config.Project, bool) {
	projects, err := store.Projects()
	if err != nil {
		return config.Project{}, false
	}

	p, err := projects.Get(id)
	if err != nil {
		return config.Project{}, false
	}

	repo, ok := p.Repository()

	return p, ok && samePath(repo.Path, path)
}

// mainWorktree returns the main worktree of the repository that contains dir.
// That directory is the path of a repository project.
func (m Manager) mainWorktree(ctx context.Context, dir string) (string, error) {
	worktrees, err := m.repo(dir).Worktrees(ctx)
	if errors.Is(err, git.ErrNotRepository) {
		return "", fmt.Errorf("%s: not inside a Git repository: %w", dir, err)
	}
	if err != nil {
		return "", err
	}

	main := worktrees[0]
	if main.Bare {
		return "", fmt.Errorf("%s is a bare repository, which soto does not support", main.Path)
	}

	return underHome(m.Home, main.Path), nil
}

// underHome rewrites a path that Git reports with resolved symbolic links so
// that it starts with the home directory as the user knows it. The path can
// then be stored with "~".
func underHome(home, path string) string {
	if known, ok := rebase(home, path); ok {
		return known
	}

	return path
}

// rebase rewrites path so that it starts with dir, without resolving symbolic
// links in dir. The boolean is false when path is not inside dir.
func rebase(dir, path string) (string, bool) {
	rel, err := filepath.Rel(canonical(dir), canonical(path))
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}

	return filepath.Join(dir, rel), true
}

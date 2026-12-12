package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

var (
	// ErrNoProject reports that neither the option nor the current directory
	// selects a project.
	ErrNoProject = errors.New("no project selected")
	// ErrNotRepository reports a directory that is not inside a Git
	// repository.
	ErrNotRepository = errors.New("not inside a Git repository")
)

// Select picks the project that a command acts on. The id from the command
// line wins. Otherwise the project comes from dir: first as a directory inside
// a workspace, then as a directory inside a source repository or one of its
// worktrees.
func Select(ctx context.Context, projects config.Projects, id, dir string) (config.Project, error) {
	if id != "" {
		return projects.Get(id)
	}

	if p, ok := byWorkspaceDir(projects, dir); ok {
		return p, p.Err
	}

	if p, ok := bySourceRepository(ctx, projects, dir); ok {
		return p, nil
	}

	return config.Project{}, ErrNoProject
}

func byWorkspaceDir(projects config.Projects, dir string) (config.Project, bool) {
	var match config.Project
	found := false

	for _, p := range projects {
		// Workspace roots can be nested, so the deepest directory wins.
		if contains(p.WorkspacesDir(), dir) && len(p.WorkspacesDir()) > len(match.WorkspacesDir()) {
			match, found = p, true
		}
	}

	return match, found
}

func bySourceRepository(ctx context.Context, projects config.Projects, dir string) (config.Project, bool) {
	common, err := git.CommonDir(ctx, dir)
	if err != nil {
		return config.Project{}, false
	}

	for _, p := range projects {
		if p.Err != nil || p.IsGroup() {
			continue
		}

		if source, ok := sourceCommonDir(ctx, p.Path); ok && samePath(source, common) {
			return p, true
		}
	}

	return config.Project{}, false
}

func sourceCommonDir(ctx context.Context, path string) (string, bool) {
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

	common, err := git.CommonDir(ctx, path)

	return common, err == nil
}

// SourceRepository returns the main worktree of the repository that contains
// dir. That directory is the path of a repository project.
func SourceRepository(ctx context.Context, cfg *config.Config, dir string) (string, error) {
	worktrees, err := git.Repo{Dir: dir}.Worktrees(ctx)
	if err != nil {
		return "", fmt.Errorf("%s: %w", dir, ErrNotRepository)
	}

	main := worktrees[0]
	if main.Bare {
		return "", fmt.Errorf("%s is a bare repository, which soto does not support", main.Path)
	}

	return underHome(cfg.Home, main.Path), nil
}

// underHome rewrites a path that Git reports with resolved symbolic links so
// that it starts with the home directory as the user knows it. The path can
// then be stored with "~".
func underHome(home, path string) string {
	rel, err := filepath.Rel(canonical(home), canonical(path))
	if err != nil || !filepath.IsLocal(rel) {
		return path
	}

	return filepath.Join(home, rel)
}

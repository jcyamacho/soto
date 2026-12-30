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

// Select picks the project that a command acts on. The id from the command
// line wins. Otherwise the project comes from dir: first as a directory inside
// a workspace, then as a directory inside a source repository or one of its
// worktrees.
func Select(ctx context.Context, projects config.Projects, id, dir string) (config.Project, error) {
	if id == "" {
		id = workspaceOwner(projects, dir)
	}

	if id != "" {
		return projects.Get(id)
	}

	return bySourceRepository(ctx, projects, dir)
}

// workspaceOwner returns the id of the project whose workspaces contain dir, or
// an empty id. The project can be invalid, so that the command fails with the
// reason.
func workspaceOwner(projects config.Projects, dir string) string {
	owner, deepest := "", ""

	consider := func(id, workspacesDir string) {
		// Workspace roots can be nested, so the deepest directory wins.
		if contains(workspacesDir, dir) && len(workspacesDir) > len(deepest) {
			owner, deepest = id, workspacesDir
		}
	}

	for _, p := range projects.Valid {
		consider(p.ID, p.WorkspacesDir())
	}

	for _, p := range projects.Invalid {
		consider(p.ID, p.WorkspacesDir)
	}

	return owner
}

func bySourceRepository(ctx context.Context, projects config.Projects, dir string) (config.Project, error) {
	common, err := git.CommonDir(ctx, dir)
	if errors.Is(err, git.ErrNotRepository) {
		return config.Project{}, ErrNoProject
	}
	if err != nil {
		return config.Project{}, err
	}

	for _, p := range projects.Valid {
		if p.Group {
			continue
		}

		if dir, ok := sourceCommonDir(ctx, p.Repos[0].Path); ok && samePath(dir, common) {
			return p, nil
		}
	}

	return config.Project{}, ErrNoProject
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
	if errors.Is(err, git.ErrNotRepository) {
		return "", fmt.Errorf("%s: %w: %v", dir, ErrNotRepository, err)
	}
	if err != nil {
		return "", err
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

package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/jcyamacho/soto/internal/config"
)

// ProjectState is the condition of a registered project.
type ProjectState int

const (
	// ProjectOK is a repository project that a command can use, or a group
	// project. The repositories of a group project have their own states.
	ProjectOK ProjectState = iota + 1
	// ProjectMissing is a repository project whose path does not exist.
	ProjectMissing
	// ProjectUnusable is a repository project whose path is not the main
	// worktree of a repository that soto can use.
	ProjectUnusable
	// ProjectInvalid is a project whose configuration breaks a rule.
	ProjectInvalid
)

// ProjectStatus is a registered project together with its condition.
type ProjectStatus struct {
	ID    string
	State ProjectState
	// Project is the zero value for ProjectInvalid.
	Project config.Project
	// Err is the reason of ProjectUnusable and ProjectInvalid, or nil.
	Err error
}

// ProjectStatuses reads the condition of every project, sorted by id.
func (m Manager) ProjectStatuses(ctx context.Context, projects config.Projects) []ProjectStatus {
	statuses := mapParallel(projects.Valid, func(p config.Project) ProjectStatus {
		state, err := m.projectState(ctx, p)

		return ProjectStatus{ID: p.ID, State: state, Project: p, Err: err}
	})

	for _, invalid := range projects.Invalid {
		statuses = append(statuses, ProjectStatus{ID: invalid.ID, State: ProjectInvalid, Err: invalid})
	}

	slices.SortFunc(statuses, func(a, b ProjectStatus) int { return cmp.Compare(a.ID, b.ID) })

	return statuses
}

// projectState reads the condition of a valid project. The error is the reason
// of ProjectUnusable.
func (m Manager) projectState(ctx context.Context, p config.Project) (ProjectState, error) {
	repo, ok := p.Repository()
	if !ok {
		return ProjectOK, nil
	}

	if _, err := os.Stat(repo.Path); errors.Is(err, fs.ErrNotExist) {
		return ProjectMissing, nil
	}

	if _, err := m.source(repo).worktrees(ctx); err != nil {
		return ProjectUnusable, fmt.Errorf("project %q: %w", p.ID, err)
	}

	return ProjectOK, nil
}

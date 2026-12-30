package workspace

import (
	"errors"
	"fmt"
)

var (
	// ErrNoProject reports that neither the option nor the current directory
	// selects a project.
	ErrNoProject = errors.New("no project selected")
	// ErrNotRepository reports a directory that is not inside a Git
	// repository.
	ErrNotRepository = errors.New("not inside a Git repository")
	// ErrOutsideWorkspace reports that no branch was given and that the current
	// directory does not select a workspace.
	ErrOutsideWorkspace = errors.New("the current directory is not inside a workspace")
)

// NotFoundError reports a branch that has no workspace.
type NotFoundError struct {
	ProjectID string
	Branch    string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("the workspace %q of project %q does not exist", e.Branch, e.ProjectID)
}

// MissingWorktreeError reports a workspace without the worktree of one
// repository. Creating the workspace again adds it.
type MissingWorktreeError struct {
	ProjectID string
	Branch    string
	RepoID    string
	// Dir is where the worktree belongs.
	Dir string
}

func (e *MissingWorktreeError) Error() string {
	return fmt.Sprintf("%s: no worktree at %s", e.RepoID, e.Dir)
}

// BaseError reports that create has no commit to start a new branch from.
type BaseError struct {
	Reason string
	// File is the configuration file that can set the base.
	File string
}

func (e *BaseError) Error() string {
	return fmt.Sprintf("%s; set base in %s", e.Reason, e.File)
}

// ForceError reports a failed check of remove that RemoveOptions.Force skips.
type ForceError struct {
	Reason string
	// Discards is true when the removal would discard changes or files.
	Discards bool
}

func (e *ForceError) Error() string { return e.Reason }

// joinChecks joins the failed checks of one repository or one branch, and adds
// its name to each of them. It ignores nil errors.
func joinChecks(name string, errs ...error) error {
	named := make([]error, len(errs))
	for i, err := range errs {
		if err != nil {
			named[i] = fmt.Errorf("%s: %w", name, err)
		}
	}

	return errors.Join(named...)
}

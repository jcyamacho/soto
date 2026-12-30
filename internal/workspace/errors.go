package workspace

import (
	"errors"
	"fmt"

	"github.com/jcyamacho/soto/internal/git"
)

var (
	// ErrNoProject reports that neither the option nor the current directory
	// selects a project.
	ErrNoProject = errors.New("no project selected")
	// ErrNotRepository reports a directory that is not inside a Git
	// repository.
	ErrNotRepository = git.ErrNotRepository
	// ErrOutsideWorkspace reports that no branch was given and that the current
	// directory does not select a workspace.
	ErrOutsideWorkspace = errors.New("the current directory is not inside a workspace")
)

// CheckError reports the failed checks of one repository or of one workspace. A
// command with a failed check changes nothing.
type CheckError struct {
	// Subject is the id of the repository or the branch of the workspace.
	Subject string
	// Err joins the failed checks.
	Err error
}

func (e *CheckError) Error() string { return e.Subject + ": " + e.Err.Error() }

func (e *CheckError) Unwrap() error { return e.Err }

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
	// Dir is where the worktree belongs.
	Dir string
}

func (e *MissingWorktreeError) Error() string { return "no worktree at " + e.Dir }

// BaseError reports that create has no commit to start a new branch from.
type BaseError struct {
	Reason string
	// File is the configuration file that can set the base.
	File string
}

func (e *BaseError) Error() string { return e.Reason }

// ForceError reports a failed check of remove that RemoveOptions.Force skips.
type ForceError struct {
	Reason string
	// Discards is true when the removal would discard changes or files.
	Discards bool
}

func (e *ForceError) Error() string { return e.Reason }

// RegisterError reports a repository that soto cannot register under the name
// of its directory. Another id can work.
type RegisterError struct {
	// Path is the main worktree of the repository.
	Path string
	Err  error
}

func (e *RegisterError) Error() string { return fmt.Sprintf("cannot register %s: %v", e.Path, e.Err) }

func (e *RegisterError) Unwrap() error { return e.Err }

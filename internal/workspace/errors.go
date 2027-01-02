package workspace

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jcyamacho/soto/internal/git"
)

var (
	// ErrNoProject reports that neither the option nor the current directory
	// selects a project.
	ErrNoProject = errors.New("the current directory is not inside a workspace or a registered repository")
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

// AmbiguousBranchError reports a branch of a repository project that is checked
// out in several worktrees. Git allows that only when it is forced.
type AmbiguousBranchError struct {
	Branch string
	// Dirs are the directories of the worktrees.
	Dirs []string
}

func (e *AmbiguousBranchError) Error() string {
	return fmt.Sprintf("branch %q is checked out in several worktrees: %s", e.Branch, strings.Join(e.Dirs, ", "))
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

// DeletedDirError reports a worktree that Git still lists although its directory
// was deleted. Pruning the worktrees of the repository removes it from the list.
type DeletedDirError struct {
	// Dir is the deleted directory.
	Dir string
	// RepoPath is the main worktree of the repository.
	RepoPath string
}

func (e *DeletedDirError) Error() string { return deletedDirText(e.Dir) }

// AmbiguousRemoteError reports a repository whose remotes do not show which one
// soto must use.
type AmbiguousRemoteError struct {
	Remotes []string
	// File is the configuration file that can set the remote.
	File string
}

func (e *AmbiguousRemoteError) Error() string {
	return fmt.Sprintf("cannot choose a remote: none of the remotes %s is named %s", strings.Join(e.Remotes, ", "), defaultRemote)
}

// SetupError reports a setup script that failed. The workspace stays, and create
// runs the script again only with SetupAllWorktrees.
type SetupError struct {
	// ProjectID is the project of the workspace, which is not always the project
	// of the script.
	ProjectID string
	Branch    string
	Err       error
}

func (e *SetupError) Error() string { return e.Err.Error() }

func (e *SetupError) Unwrap() error { return e.Err }

// TeardownError reports a teardown script that failed. The worktree of the
// repository stays, or the whole workspace for the script of a group project.
// RemoveOptions.SkipTeardown removes them without any script.
type TeardownError struct {
	Err error
}

func (e *TeardownError) Error() string { return e.Err.Error() }

func (e *TeardownError) Unwrap() error { return e.Err }

// BaseError reports that create has no commit to start a new branch from.
type BaseError struct {
	Reason string
	// File is the configuration file that can set the base.
	File string
}

func (e *BaseError) Error() string { return e.Reason }

// CurrentDirError reports that remove would delete the current directory, and
// that the caller did not set RemoveOptions.CanLeave.
type CurrentDirError struct {
	ProjectID string
	// Dir is the directory of the workspace.
	Dir string
	// ExitDir is a directory outside the workspace. It does not always select
	// the project of the workspace.
	ExitDir string
}

func (e *CurrentDirError) Error() string {
	return "the current directory is inside the workspace " + e.Dir
}

// LockedError reports a worktree that the user or a tool locked in Git. remove
// keeps it, also with RemoveOptions.Force.
type LockedError struct {
	// Dir is the directory of the worktree.
	Dir string
	// RepoPath is the main worktree of the repository.
	RepoPath string
	// Reason is empty when the lock has no reason.
	Reason string
}

func (e *LockedError) Error() string {
	if e.Reason == "" {
		return fmt.Sprintf("the worktree %s is locked", e.Dir)
	}

	return fmt.Sprintf("the worktree %s is locked (%s)", e.Dir, e.Reason)
}

// NestedWorktreeError reports a workspace whose directory contains worktrees that
// do not belong to it. Their changes would be lost without a check, so remove
// keeps the workspace, also with RemoveOptions.Force.
type NestedWorktreeError struct {
	// Dir is the directory of the workspace.
	Dir string
	// Nested are the directories of the other worktrees.
	Nested []string
}

func (e *NestedWorktreeError) Error() string {
	return fmt.Sprintf("the workspace %s contains other worktrees: %s", e.Dir, strings.Join(e.Nested, ", "))
}

// ForceReason says why remove needs RemoveOptions.Force.
type ForceReason int

const (
	// ForceOtherBranch is a worktree that is not on the branch of the
	// workspace.
	ForceOtherBranch ForceReason = iota + 1
	// ForceDeletedDir is a worktree that Git still lists although its directory
	// was deleted.
	ForceDeletedDir
	// ForceUnreadable is a worktree that Git cannot read, so soto does not know
	// what would be lost.
	ForceUnreadable
	// ForceDirty is a worktree with uncommitted changes or untracked files.
	ForceDirty
	// ForceSubmodules is a worktree with initialized submodules.
	ForceSubmodules
	// ForceForeignFiles is the directory of a group workspace with files that
	// soto did not create.
	ForceForeignFiles
)

// ForceError reports a failed check of remove that RemoveOptions.Force skips.
type ForceError struct {
	Reason ForceReason
	// Dir is the directory of the worktree or of the group workspace.
	Dir string
	// Branch is the branch of the worktree for ForceOtherBranch. It is empty
	// when HEAD is detached.
	Branch string
	// Files are the names of the files for ForceForeignFiles.
	Files []string
	// Err is the reason why Git cannot read the worktree for ForceUnreadable.
	Err error
}

func (e *ForceError) Error() string {
	switch e.Reason {
	case ForceOtherBranch:
		return fmt.Sprintf("the worktree %s is on %s", e.Dir, checkoutText(e.Branch))
	case ForceDeletedDir:
		return deletedDirText(e.Dir)
	case ForceUnreadable:
		return fmt.Sprintf("cannot read the worktree %s: %v", e.Dir, e.Err)
	case ForceDirty:
		return fmt.Sprintf("the worktree %s has uncommitted changes or untracked files", e.Dir)
	case ForceSubmodules:
		return fmt.Sprintf("the worktree %s contains initialized submodules, whose unpushed commits would be lost", e.Dir)
	case ForceForeignFiles:
		return fmt.Sprintf("%s contains files that soto did not create (%s)", e.Dir, strings.Join(e.Files, ", "))
	}

	return fmt.Sprintf("%s cannot be removed", e.Dir)
}

func (e *ForceError) Unwrap() error { return e.Err }

func deletedDirText(dir string) string {
	return fmt.Sprintf("the worktree %s is registered in Git but its directory is missing", dir)
}

// checkoutText names what is checked out in a worktree. The branch is empty when
// HEAD is detached.
func checkoutText(branch string) string {
	if branch == "" {
		return "a detached HEAD"
	}

	return fmt.Sprintf("branch %q", branch)
}

// RegisterError reports a repository that soto cannot register under the name
// of its directory. Another id can work.
type RegisterError struct {
	// Path is the main worktree of the repository.
	Path string
	Err  error
}

func (e *RegisterError) Error() string { return fmt.Sprintf("cannot register %s: %v", e.Path, e.Err) }

func (e *RegisterError) Unwrap() error { return e.Err }

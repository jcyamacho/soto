package cli

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jcyamacho/soto/internal/workspace"
)

// withHint returns the message of an error, followed by the option or the
// command that gets past it, if there is one.
func withHint(err error) string {
	text := hint(err)
	if text == "" {
		return err.Error()
	}

	return err.Error() + "; " + text
}

// hint returns the advice that fits an error in every command. The functions
// whose names start with suggest add the advice that fits only some commands.
func hint(err error) string {
	if forced, ok := errors.AsType[*workspace.ForceError](err); ok {
		return forceHint(forced.Reason)
	}

	if current, ok := errors.AsType[*workspace.CurrentDirError](err); ok {
		return fmt.Sprintf("run: cd %s, and then the same command with -p %s", quote(current.ExitDir), current.ProjectID)
	}

	if deleted, ok := errors.AsType[*workspace.DeletedDirError](err); ok {
		return fmt.Sprintf("run: git -C %s worktree prune", quote(deleted.RepoPath))
	}

	if locked, ok := errors.AsType[*workspace.LockedError](err); ok {
		return fmt.Sprintf("unlock it with: git -C %s worktree unlock %s", quote(locked.RepoPath), quote(locked.Dir))
	}

	if _, ok := errors.AsType[*workspace.NestedWorktreeError](err); ok {
		return "remove them first"
	}

	if _, ok := errors.AsType[*workspace.AmbiguousBranchError](err); ok {
		return "keep the branch in only one of them"
	}

	if remote, ok := errors.AsType[*workspace.AmbiguousRemoteError](err); ok {
		return "set remote in " + remote.File
	}

	if missing, ok := errors.AsType[*workspace.MissingWorktreeError](err); ok {
		return "complete the workspace with: " + createLine(missing.ProjectID, missing.Branch)
	}

	if setup, ok := errors.AsType[*workspace.SetupError](err); ok {
		return fmt.Sprintf("run it again with: soto create -p %s --setup %s", setup.ProjectID, quote(setup.Branch))
	}

	if _, ok := errors.AsType[*workspace.TeardownError](err); ok {
		return "pass --no-teardown to remove without teardown scripts"
	}

	if base, ok := errors.AsType[*workspace.BaseError](err); ok {
		return fmt.Sprintf("set base in %s or pass --base", base.File)
	}

	if failed, ok := errors.AsType[*workspace.RegisterError](err); ok {
		return "register it under another id with: soto project add --id <id> " + quote(failed.Path)
	}

	if errors.Is(err, workspace.ErrNoProject) {
		return "pass -p <project>"
	}

	if errors.Is(err, workspace.ErrOutsideWorkspace) {
		return "pass the branch"
	}

	return ""
}

func forceHint(reason workspace.ForceReason) string {
	switch reason {
	case workspace.ForceDirty:
		return "commit them, stash them with git stash -u, or pass --force to discard them"
	case workspace.ForceForeignFiles:
		return "pass --force to discard them"
	case workspace.ForceOtherBranch, workspace.ForceDeletedDir, workspace.ForceSubmodules:
		return "pass --force to remove it"
	case workspace.ForceUnreadable:
		return "pass --force to remove it without this check"
	}

	return ""
}

// suggestCreate adds the create command to the error of a missing workspace, for
// a command that needs the workspace.
func suggestCreate(err error) error {
	missing, ok := errors.AsType[*workspace.NotFoundError](err)
	if !ok {
		return err
	}

	return fmt.Errorf("%w; create it with: %s", err, createLine(missing.ProjectID, missing.Branch))
}

// suggestProject adds the option -p to the error of a directory outside every
// repository, for a command that takes the project from the current directory.
func suggestProject(err error) error {
	if !errors.Is(err, workspace.ErrNotRepository) {
		return err
	}

	return fmt.Errorf("the current directory is not inside a workspace or a Git repository; pass -p <project>\n%w", err)
}

// createLine returns the command line that creates a workspace.
func createLine(projectID, branch string) string {
	return fmt.Sprintf("soto create -p %s %s", projectID, quote(branch))
}

var plainArgument = regexp.MustCompile(`^[A-Za-z0-9_@%+:,./-]+$`)

// quote returns arg in the form that a shell reads as one argument without any
// expansion. An argument without special characters stays as it is.
func quote(arg string) string {
	if plainArgument.MatchString(arg) {
		return arg
	}

	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/workspace"
)

// errReported ends a command with exit code 1 after its report named every
// failure.
var errReported = errors.New("the report names the failures")

// report writes the results of a command to standard error, one line for each.
type report struct {
	w       io.Writer
	idWidth int
	failed  bool
}

func newReport(w io.Writer, p config.Project) *report {
	width := 0
	for _, repo := range p.Repos {
		width = max(width, len(repo.ID))
	}

	return &report{w: w, idWidth: width}
}

func (r *report) add(result workspace.Result) {
	r.failed = r.failed || result.Failed()

	switch {
	case result.Status == workspace.StatusWarning && result.RepoID == "":
		logf(r.w, "warning: %v", result.Err)
	case result.Status == workspace.StatusWarning:
		logf(r.w, "warning: %s: %v", result.RepoID, result.Err)
	case result.RepoID == "":
		logf(r.w, "soto: %v", result.Err)
	default:
		line := fmt.Sprintf("%-*s  %-7s  %s", r.idWidth, result.RepoID, result.Status, resultDetail(result))
		logf(r.w, "%s", strings.TrimRight(line, " "))
	}
}

// err returns errReported when a result is a failure.
func (r *report) err() error {
	if r.failed {
		return errReported
	}

	return nil
}

func resultDetail(result workspace.Result) string {
	switch {
	case result.Err != nil:
		return result.Err.Error()
	case result.Status == workspace.StatusRemoved:
		return removalDetail(result)
	case result.From != "":
		return result.Branch + " from " + result.From
	}

	return result.Branch
}

func removalDetail(result workspace.Result) string {
	switch result.Outcome {
	case workspace.BranchDeleted:
		return result.Branch + ", branch deleted"
	case workspace.BranchUnmerged:
		return result.Branch + ", branch kept (unmerged)"
	case workspace.BranchIsBase:
		return result.Branch + ", branch kept (base branch)"
	case workspace.BranchBaseUnknown:
		return result.Branch + ", branch kept (unknown base)"
	case workspace.BranchNotConsidered:
		if result.Branch == "" {
			return "worktree on a detached HEAD"
		}

		return fmt.Sprintf("worktree on branch %q", result.Branch)
	default:
		return result.Branch + ", branch kept"
	}
}

// failures returns the errors that errors.Join composed into err, or err itself
// when it is not a joined error.
func failures(err error) []error {
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return []error{err}
	}

	var all []error
	for _, err := range joined.Unwrap() {
		all = append(all, failures(err)...)
	}

	return all
}

// hint returns the text that tells the user which option or command gets past
// a failure. It follows the error message, and is empty when there is none.
func hint(err error) string {
	if forced, ok := errors.AsType[*workspace.ForceError](err); ok {
		if forced.Discards {
			return "; pass --force to discard them"
		}

		return "; pass --force to remove it"
	}

	if missing, ok := errors.AsType[*workspace.MissingWorktreeError](err); ok {
		return fmt.Sprintf("; complete the workspace with: soto create -p %s %s", missing.ProjectID, missing.Branch)
	}

	if _, ok := errors.AsType[*workspace.BaseError](err); ok {
		return " or pass --base"
	}

	if errors.Is(err, workspace.ErrOutsideWorkspace) {
		return "; pass the branch"
	}

	return ""
}

// suggestCreate adds the create command to the error of a missing workspace.
func suggestCreate(err error) error {
	missing, ok := errors.AsType[*workspace.NotFoundError](err)
	if !ok {
		return err
	}

	return fmt.Errorf("%w; create it with: soto create -p %s %s", err, missing.ProjectID, missing.Branch)
}

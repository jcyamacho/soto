package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/workspace"
)

// report writes what a command did to standard error, one line for each
// repository.
type report struct {
	w       io.Writer
	idWidth int
}

var (
	_ workspace.CreateReporter = report{}
	_ workspace.RemoveReporter = report{}
)

func newReport(w io.Writer, p config.Project) report {
	width := 0
	for _, repo := range p.Repos {
		width = max(width, len(repo.ID))
	}

	return report{w: w, idWidth: width}
}

func (r report) line(repoID, status, detail string) {
	line := fmt.Sprintf("%-*s  %-7s  %s", r.idWidth, repoID, status, detail)
	logf(r.w, "%s", strings.TrimRight(line, " "))
}

// Outdated implements workspace.CreateReporter.
func (r report) Outdated(repoID string, reason error) {
	// Git explains the failure in the first lines, and gives general advice
	// after an empty line.
	text, _, _ := strings.Cut(reason.Error(), "\n\n")
	text = strings.ReplaceAll(text, "\n", "; ")

	logf(r.w, "warning: %s: %s; soto continues with what Git has locally, which can be out of date", repoID, text)
}

// Created implements workspace.CreateReporter.
func (r report) Created(result workspace.CreateResult) {
	if result.Err != nil {
		r.line(result.RepoID, "failed", result.Err.Error())

		return
	}

	detail := result.Branch
	if result.From != "" {
		detail += " from " + result.From
	}

	r.line(result.RepoID, actionStatus(result.Action), detail)
}

func actionStatus(action workspace.CreateAction) string {
	switch action {
	case workspace.KeepWorktree:
		return "exists"
	case workspace.ReuseBranch:
		return "reused"
	case workspace.TrackBranch:
		return "tracked"
	case workspace.CreateBranch:
		return "created"
	}

	return "unknown"
}

// LinkSkipped implements workspace.CreateReporter.
func (r report) LinkSkipped(link, target string) {
	logf(r.w, "warning: %s exists, so soto did not link %s", link, target)
}

// LinksFailed implements workspace.CreateReporter.
func (r report) LinksFailed(err error) { logf(r.w, "soto: %v", err) }

// SetupFailed implements workspace.CreateReporter.
func (r report) SetupFailed(repoID string, err error) { r.line(repoID, "setup-failed", err.Error()) }

// Removed implements workspace.RemoveReporter.
func (r report) Removed(result workspace.RemoveResult) {
	if result.Err != nil {
		r.line(result.RepoID, "failed", result.Err.Error())

		return
	}

	r.line(result.RepoID, "removed", removalDetail(result))
}

// DirFailed implements workspace.RemoveReporter.
func (r report) DirFailed(err error) { logf(r.w, "soto: %v", err) }

func removalDetail(result workspace.RemoveResult) string {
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

// executed reports the result of the command of exec in one repository.
func (r report) executed(repoID string, err error) {
	if err != nil {
		r.line(repoID, "failed", err.Error())

		return
	}

	r.line(repoID, "ok", "")
}

// printError writes the error that ended a command, with one line for each
// failed check.
func printError(w io.Writer, err error) {
	for _, failed := range split(err) {
		check, ok := errors.AsType[*workspace.CheckError](failed)
		if !ok {
			logf(w, "soto: %v%s", failed, hint(failed))

			continue
		}

		for _, reason := range split(check.Err) {
			logf(w, "soto: %s: %v%s", check.Subject, reason, hint(reason))
		}
	}
}

// split returns the errors that errors.Join composed, or only err when it is
// not composed.
func split(err error) []error {
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return []error{err}
	}

	var errs []error
	for _, e := range joined.Unwrap() {
		errs = append(errs, split(e)...)
	}

	return errs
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

	if base, ok := errors.AsType[*workspace.BaseError](err); ok {
		return fmt.Sprintf("; set base in %s or pass --base", base.File)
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

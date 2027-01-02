package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/workspace"
)

// report writes what a command did to standard error, one line for each
// repository.
type report struct {
	out     output
	idWidth int
	// showProgress shows a temporary line with a text until done is called.
	showProgress func(text string) (done func())
}

var (
	_ workspace.CreateReporter = report{}
	_ workspace.RemoveReporter = report{}
)

func (a *app) newReport(p config.Project) report {
	width := 0
	for _, repo := range p.Repos {
		width = max(width, len(repo.ID))
	}

	return report{out: a.stderr, idWidth: width, showProgress: a.showProgress}
}

// statusWidth is the width of the longest status of a command that succeeds.
const statusWidth = len("removed")

// line writes one report line. The detail can contain styles already.
func (r report) line(repoID string, status span, detail string) {
	line := fmt.Sprintf("%-*s  %s  %s", r.idWidth, repoID, r.out.renderPadded(status, statusWidth), detail)
	logf(r.out.w, "%s", strings.TrimRight(line, " "))
}

// Outdated implements workspace.CreateReporter.
func (r report) Outdated(repoID string, reason error) {
	// Git explains the failure in the first lines, and gives general advice
	// after an empty line.
	text, _, _ := strings.Cut(reason.Error(), "\n\n")
	text = strings.ReplaceAll(text, "\n", "; ")

	r.out.warnf("%s: %s; soto continues with what Git has locally, which can be out of date", repoID, text)
}

// Creating implements workspace.CreateReporter.
func (r report) Creating(repoID string) (done func()) {
	return r.showProgress("Creating " + repoID)
}

// Created implements workspace.CreateReporter.
func (r report) Created(result workspace.CreateResult) {
	if result.Err != nil {
		r.line(result.RepoID, span{"failed", red}, result.Err.Error())

		return
	}

	detail := result.Branch
	if result.From != "" {
		detail += " " + r.out.render(span{"from " + result.From, faint})
	}

	r.line(result.RepoID, actionStatus(result.Action), detail)
}

func actionStatus(action workspace.CreateAction) span {
	switch action {
	case workspace.KeepWorktree:
		return span{"exists", faint}
	case workspace.ReuseBranch:
		return span{"reused", cyan}
	case workspace.TrackBranch:
		return span{"tracked", cyan}
	case workspace.CreateBranch:
		return span{"created", green}
	}

	return span{"unknown", plain}
}

// LinkSkipped implements workspace.CreateReporter.
func (r report) LinkSkipped(link, target string) {
	r.out.warnf("%s exists, so soto did not link %s", link, target)
}

// LinksFailed implements workspace.CreateReporter.
func (r report) LinksFailed(err error) { r.out.errorf("%v", err) }

// SetupFailed implements workspace.CreateReporter.
func (r report) SetupFailed(projectID string, err error) {
	r.line(projectID, span{"setup-failed", red}, withHint(err))
}

// Removing implements workspace.RemoveReporter.
func (r report) Removing(repoID string) (done func()) {
	return r.showProgress("Removing " + repoID)
}

// Removed implements workspace.RemoveReporter.
func (r report) Removed(result workspace.RemoveResult) {
	if result.Err != nil {
		r.line(result.RepoID, span{"failed", red}, result.Err.Error())

		return
	}

	r.line(result.RepoID, span{"removed", green}, r.removalDetail(result))
}

// TeardownFailed implements workspace.RemoveReporter.
func (r report) TeardownFailed(projectID string, err error) {
	r.line(projectID, span{"teardown-failed", red}, withHint(err))
}

// DirFailed implements workspace.RemoveReporter.
func (r report) DirFailed(err error) { r.out.errorf("%v", err) }

func (r report) removalDetail(result workspace.RemoveResult) string {
	switch result.Outcome {
	case workspace.BranchDeleted:
		return result.Branch + ", branch deleted"
	case workspace.BranchKept:
		return result.Branch + ", branch kept"
	case workspace.BranchUnmerged:
		return result.Branch + ", " + r.out.render(span{"branch kept (unmerged)", yellow})
	case workspace.BranchIsBase:
		return result.Branch + ", branch kept (base branch)"
	case workspace.BranchBaseUnknown:
		return result.Branch + ", " + r.out.render(span{"branch kept (unknown base)", yellow})
	case workspace.BranchNotConsidered:
		if result.Branch == "" {
			return "worktree on a detached HEAD"
		}

		return fmt.Sprintf("worktree on branch %q", result.Branch)
	}

	return result.Branch
}

// executed reports the result of the command of exec in one repository.
func (r report) executed(repoID string, err error) {
	if err != nil {
		r.line(repoID, span{"failed", red}, err.Error())

		return
	}

	r.line(repoID, span{"ok", green}, "")
}

// printError writes the error that ended a command, with one line for each
// failed check.
func printError(out output, err error) {
	for _, failed := range split(err) {
		check, ok := errors.AsType[*workspace.CheckError](failed)
		if !ok {
			out.errorf("%s", withHint(failed))

			continue
		}

		for _, reason := range split(check.Err) {
			out.errorf("%s: %s", check.Subject, withHint(reason))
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

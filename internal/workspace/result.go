package workspace

// Status says what a command did.
type Status string

const (
	// StatusExists, StatusReused, StatusTracked, and StatusCreated are the
	// cases of create.
	StatusExists  Status = "exists"
	StatusReused  Status = "reused"
	StatusTracked Status = "tracked"
	StatusCreated Status = "created"

	StatusRemoved     Status = "removed"
	StatusOK          Status = "ok"
	StatusWarning     Status = "warning"
	StatusFailed      Status = "failed"
	StatusSetupFailed Status = "setup-failed"
)

// Result is what a command did for one repository. A command reports each
// result as soon as it has it.
type Result struct {
	// RepoID is empty when the result concerns the workspace directory.
	RepoID string
	Status Status
	// Branch is the branch of the worktree. It is empty when HEAD is detached,
	// and in the results of a command that does not change branches.
	Branch string
	// From is where create took a branch from: the base of a new branch, or the
	// branch on the remote.
	From string
	// Outcome is what remove did with the local branch.
	Outcome BranchOutcome
	// Err is the reason for a warning or a failure.
	Err error
}

// Failed reports whether the command could not do its work.
func (r Result) Failed() bool {
	return r.Status == StatusFailed || r.Status == StatusSetupFailed
}

func failed(repoID string, err error) Result {
	return Result{RepoID: repoID, Status: StatusFailed, Err: err}
}

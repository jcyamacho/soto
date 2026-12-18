package workspace

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"syscall"
	"time"

	"github.com/jcyamacho/soto/internal/config"
)

// stopDelay is how long a command gets to end after soto asks it to stop.
const stopDelay = 5 * time.Second

// stoppable returns a command that receives SIGTERM when ctx is canceled, and
// is killed only when it still runs after stopDelay. A command that is killed
// at once cannot clean up, and can leave a lock file behind.
func stoppable(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = stopDelay

	return cmd
}

// Target finds the workspace that a command runs in: the workspace of branch,
// or, when branch is empty, the workspace of p that contains dir. It returns
// every failed check, and every member worktree must be on the branch of the
// workspace.
func Target(ctx context.Context, projects config.Projects, p config.Project, branch, dir string) (Workspace, []error) {
	ws, err := locate(ctx, projects, p, branch, dir)
	if err != nil {
		return Workspace{}, []error{err}
	}

	var errs []error
	for _, member := range ws.Members {
		if err := checkOnBranch(p, ws, member); err != nil {
			errs = append(errs, err)
		}
	}

	return ws, errs
}

func locate(ctx context.Context, projects config.Projects, p config.Project, branch, dir string) (Workspace, error) {
	if branch != "" {
		ws, found, err := Find(ctx, projects, p, branch)
		if err != nil {
			return Workspace{}, err
		}

		if !found {
			return Workspace{}, fmt.Errorf("the workspace %q of project %q does not exist; create it with: soto create -p %s %s", branch, p.ID, p.ID, branch)
		}

		return ws, nil
	}

	workspaces, err := List(ctx, projects, []config.Project{p})
	if err != nil {
		return Workspace{}, err
	}

	for _, ws := range workspaces {
		if contains(ws.Dir, dir) {
			return ws, nil
		}
	}

	return Workspace{}, fmt.Errorf("the current directory is not inside a workspace of project %q; pass the branch", p.ID)
}

func checkOnBranch(p config.Project, ws Workspace, member Member) error {
	switch {
	case !member.Worktree:
		return fmt.Errorf("%s: no worktree at %s; complete the workspace with: soto create -p %s %s", member.Repo.ID, member.Dir, p.ID, ws.Branch)
	// Git lists a worktree until it is pruned, also after its directory is
	// deleted.
	case !isDir(member.Dir):
		return fmt.Errorf("%s: the worktree %s is registered in Git but its directory is missing; run: git -C %s worktree prune", member.Repo.ID, member.Dir, member.Repo.Path)
	case !member.on(ws.Branch):
		return fmt.Errorf("%s: the worktree at %s is on %s, not branch %q", member.Repo.ID, member.Dir, checkout(member), ws.Branch)
	}

	return nil
}

// Exec runs a command in every member worktree, one after another in the
// order of the members, and writes one report line for each. It continues
// after a failure and reports whether the command succeeded everywhere.
//
// The command receives no input and the environment in environ. Its standard
// output goes to stdout and its standard error to stderr, where the report
// lines also go.
func (w Workspace) Exec(ctx context.Context, stdout, stderr io.Writer, environ, command []string) bool {
	rep := newReport(stderr, repos(w))
	ok := true

	for _, member := range w.Members {
		cmd := stoppable(ctx, command[0], command[1:]...)
		cmd.Dir = member.Dir
		// With an explicit environment, os/exec does not set PWD to the
		// working directory of the command.
		cmd.Env = append(slices.Clip(environ), "PWD="+member.Dir)
		cmd.Stdout = stdout
		cmd.Stderr = stderr

		if err := cmd.Run(); err != nil {
			rep.line(member.Repo.ID, "failed", err.Error())
			ok = false

			continue
		}

		rep.line(member.Repo.ID, "ok", "")
	}

	return ok
}

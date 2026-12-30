package workspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Execute creates the worktrees, links the files of a group project, and runs
// the setup scripts. It continues after a failure and does not undo what it
// created: running create again completes the workspace.
func (p *CreatePlan) Execute(ctx context.Context, runner Runner, report func(Result)) {
	for _, member := range p.members {
		if member.warning != nil {
			report(Result{RepoID: member.source.ID, Status: StatusWarning, Err: member.warning})
		}
	}

	parent := filepath.Dir(p.Dir)
	if p.project.Group {
		parent = p.Dir
	}

	mkdirErr := os.MkdirAll(parent, 0o755)

	var created []memberPlan

	for _, member := range p.members {
		err := mkdirErr
		if err == nil {
			err = p.addWorktree(ctx, member)
		}

		if err != nil {
			report(failed(member.source.ID, err))

			continue
		}

		report(Result{RepoID: member.source.ID, Status: member.status, Branch: p.opts.Branch, From: member.from})

		if member.status != StatusExists {
			created = append(created, member)
		}
	}

	if p.project.Group && mkdirErr == nil {
		p.linkFiles(report)
	}

	if p.opts.NoSetup {
		return
	}

	for _, member := range created {
		if err := p.runSetup(ctx, runner, member); err != nil {
			report(Result{RepoID: member.source.ID, Status: StatusSetupFailed, Err: err})
		}
	}
}

func (p *CreatePlan) addWorktree(ctx context.Context, member memberPlan) error {
	repo, branch := member.source.git, p.opts.Branch

	switch member.status {
	case StatusExists:
		return nil
	case StatusReused:
		return repo.AddWorktree(ctx, member.dir, branch)
	case StatusTracked:
		return repo.AddTrackingWorktree(ctx, member.dir, branch, member.remote)
	default:
		// The branch starts at the commit that the check step resolved, also
		// when the base moved since then.
		return repo.AddNewBranchWorktree(ctx, member.dir, branch, member.start)
	}
}

func (p *CreatePlan) linkFiles(report func(Result)) {
	warnings, err := linkFiles(p.project.FilesDir(), p.Dir)

	for _, warning := range warnings {
		report(Result{Status: StatusWarning, Err: warning})
	}

	if err != nil {
		report(failed("", err))
	}
}

func (p *CreatePlan) runSetup(ctx context.Context, runner Runner, member memberPlan) error {
	script := member.source.SetupScript()

	info, err := os.Stat(script)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	if info.Mode()&0o111 == 0 {
		return fmt.Errorf("%s is not executable", script)
	}

	variables := []string{
		"SOTO_PROJECT=" + member.source.ID,
		"SOTO_BRANCH=" + p.opts.Branch,
		"SOTO_SOURCE=" + member.source.Path,
		"SOTO_WORKTREE=" + member.dir,
		"SOTO_WORKSPACE=" + p.Dir,
	}

	if err := runner.run(ctx, member.dir, variables, script); err != nil {
		return fmt.Errorf("%s: %w", script, err)
	}

	return nil
}

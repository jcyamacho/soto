package workspace

import "context"

// SetupPolicy says in which worktrees create runs the setup scripts.
type SetupPolicy int

const (
	// SetupNewWorktrees runs a script only in a worktree that create adds, and
	// the script of a group project only when create adds a worktree.
	SetupNewWorktrees SetupPolicy = iota
	// SetupAllWorktrees runs a script also in a worktree that exists, and always
	// runs the script of a group project.
	SetupAllWorktrees
	// SetupNone runs no script.
	SetupNone
)

// includes reports whether create runs the setup script in the worktree that
// results from action.
func (p SetupPolicy) includes(action CreateAction) bool {
	switch p {
	case SetupNewWorktrees:
		return action != KeepWorktree
	case SetupAllWorktrees:
		return true
	case SetupNone:
		return false
	}

	return false
}

// runSetup runs the setup script of one repository in its worktree. Without a
// script it does nothing.
func (p *CreatePlan) runSetup(ctx context.Context, runner Runner, member memberPlan) error {
	script := worktreeScript{
		file:      member.source.SetupScript(),
		repo:      member.source.Repository,
		branch:    p.branch,
		worktree:  member.dir,
		workspace: p.Dir,
	}

	return script.run(ctx, runner)
}

// runGroupSetup runs the setup script of the group project in the workspace
// directory. Without a script it does nothing.
func (p *CreatePlan) runGroupSetup(ctx context.Context, runner Runner) error {
	script := groupScript{
		file:      p.project.SetupScript(),
		project:   p.project,
		branch:    p.branch,
		workspace: p.Dir,
	}

	return script.run(ctx, runner)
}

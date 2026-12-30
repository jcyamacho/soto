package workspace

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/jcyamacho/soto/internal/config"
)

// setupTemplate documents the variables that runSetup sets.
//
//go:embed setup.sh
var setupTemplate []byte

// SetupPolicy says in which worktrees create runs the setup scripts.
type SetupPolicy int

const (
	// SetupNewWorktrees runs a script only in a worktree that create adds.
	SetupNewWorktrees SetupPolicy = iota
	// SetupAllWorktrees runs a script also in a worktree that exists.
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

// AddSetupScript creates the setup script of a repository from a template. It
// leaves an existing script unchanged.
func AddSetupScript(repo config.Repository) error {
	_, err := os.Stat(repo.SetupScript())
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return os.WriteFile(repo.SetupScript(), setupTemplate, 0o755)
}

// runSetup runs the setup script of one repository in its new worktree. Without
// a script it does nothing.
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
		"SOTO_BRANCH=" + p.branch,
		"SOTO_SOURCE=" + member.source.Path,
		"SOTO_WORKTREE=" + member.dir,
		"SOTO_WORKSPACE=" + p.Dir,
	}

	if err := runner.Run(ctx, member.dir, variables, script); err != nil {
		return fmt.Errorf("%s: %w", script, err)
	}

	return nil
}

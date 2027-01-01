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

// The templates document the variables that worktreeScript and groupScript set.
var (
	//go:embed templates/setup.sh
	setupTemplate []byte
	//go:embed templates/teardown.sh
	teardownTemplate []byte
	//go:embed templates/group_setup.sh
	groupSetupTemplate []byte
	//go:embed templates/group_teardown.sh
	groupTeardownTemplate []byte
)

// AddSetupScript creates the setup script of a project from the template for
// its form. It leaves an existing script unchanged.
func AddSetupScript(p config.Project) error {
	if p.Group {
		return addScript(p.SetupScript(), groupSetupTemplate)
	}

	return addScript(p.SetupScript(), setupTemplate)
}

// AddTeardownScript creates the teardown script of a project from the template
// for its form. It leaves an existing script unchanged.
func AddTeardownScript(p config.Project) error {
	if p.Group {
		return addScript(p.TeardownScript(), groupTeardownTemplate)
	}

	return addScript(p.TeardownScript(), teardownTemplate)
}

func addScript(file string, template []byte) error {
	_, err := os.Stat(file)
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return os.WriteFile(file, template, 0o755)
}

// worktreeScript is a script of a repository project that soto runs in one
// worktree.
type worktreeScript struct {
	file   string
	repo   config.Repository
	branch string
	// worktree is the directory in which the script runs.
	worktree string
	// workspace is the directory of the workspace that has the worktree.
	workspace string
}

func (s worktreeScript) run(ctx context.Context, runner Runner) error {
	return runScript(ctx, runner, s.file, s.worktree, []string{
		"SOTO_PROJECT=" + s.repo.ID,
		"SOTO_BRANCH=" + s.branch,
		"SOTO_SOURCE=" + s.repo.Path,
		"SOTO_WORKTREE=" + s.worktree,
		"SOTO_WORKSPACE=" + s.workspace,
	})
}

// groupScript is a script of a group project that soto runs once in a
// workspace.
type groupScript struct {
	file    string
	project config.Project
	branch  string
	// workspace is the directory in which the script runs.
	workspace string
}

func (s groupScript) run(ctx context.Context, runner Runner) error {
	return runScript(ctx, runner, s.file, s.workspace, []string{
		"SOTO_PROJECT=" + s.project.ID,
		"SOTO_BRANCH=" + s.branch,
		"SOTO_WORKSPACE=" + s.workspace,
	})
}

// runScript runs the script file in dir, with variables added to the
// environment. Without the file it does nothing.
func runScript(ctx context.Context, runner Runner, file, dir string, variables []string) error {
	info, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	if info.Mode()&0o111 == 0 {
		return fmt.Errorf("%s is not executable", file)
	}

	if err := runner.Run(ctx, dir, variables, file); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}

	return nil
}

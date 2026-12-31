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

// The templates document the variables that worktreeScript sets.
var (
	//go:embed setup.sh
	setupTemplate []byte
	//go:embed teardown.sh
	teardownTemplate []byte
)

// AddSetupScript creates the setup script of a repository from a template. It
// leaves an existing script unchanged.
func AddSetupScript(repo config.Repository) error {
	return addScript(repo.SetupScript(), setupTemplate)
}

// AddTeardownScript creates the teardown script of a repository from a template.
// It leaves an existing script unchanged.
func AddTeardownScript(repo config.Repository) error {
	return addScript(repo.TeardownScript(), teardownTemplate)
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

// run runs the script. Without the file it does nothing.
func (s worktreeScript) run(ctx context.Context, runner Runner) error {
	info, err := os.Stat(s.file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	if info.Mode()&0o111 == 0 {
		return fmt.Errorf("%s is not executable", s.file)
	}

	variables := []string{
		"SOTO_PROJECT=" + s.repo.ID,
		"SOTO_BRANCH=" + s.branch,
		"SOTO_SOURCE=" + s.repo.Path,
		"SOTO_WORKTREE=" + s.worktree,
		"SOTO_WORKSPACE=" + s.workspace,
	}

	if err := runner.Run(ctx, s.worktree, variables, s.file); err != nil {
		return fmt.Errorf("%s: %w", s.file, err)
	}

	return nil
}

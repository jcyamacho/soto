package cli

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/workspace"
)

type removeOptions struct {
	project        string
	branches       []string
	force          bool
	keepBranches   bool
	deleteBranches bool
	noTeardown     bool
}

func (o removeOptions) branchPolicy() workspace.BranchPolicy {
	switch {
	case o.keepBranches:
		return workspace.KeepBranches
	case o.deleteBranches:
		return workspace.DeleteBranches
	}

	return workspace.DeleteMergedBranches
}

func (a *app) removeCommand() *cobra.Command {
	var opts removeOptions

	cmd := &cobra.Command{
		Use:   "remove [-p <project>] [--force] [--no-teardown] [--keep-branches | --delete-branches] <branch>...",
		Short: "Remove the workspaces of branches",
		Long: "Removes one or more workspaces of one project. Before it removes a worktree,\n" +
			"soto runs the teardown script of its repository, and keeps the worktree when\n" +
			"the script fails. For a group project, soto first runs the teardown script of\n" +
			"the group, and keeps the whole workspace when that script fails. After it\n" +
			"removes a worktree, soto deletes the local branch only when no change would be\n" +
			"lost.\n\n" +
			"With shell integration, soto also removes the workspace that contains the\n" +
			"current directory, and then changes to the source repository or to the\n" +
			"workspace root.",
		Args:                  checkArgs(cobra.MinimumNArgs(1)),
		DisableFlagsInUseLine: true,
		ValidArgsFunction:     a.completeBranches(&opts.project, a.branchesWithWorkspace),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.branches = args

			return a.remove(cmd.Context(), opts)
		},
	}

	a.projectFlag(cmd, &opts.project)
	cmd.Flags().BoolVar(&opts.force, "force", false, "discard changes, untracked files, and files that soto did not create")
	cmd.Flags().BoolVar(&opts.noTeardown, "no-teardown", false, "do not run teardown scripts")
	cmd.Flags().BoolVar(&opts.keepBranches, "keep-branches", false, "keep every branch")
	cmd.Flags().BoolVar(&opts.deleteBranches, "delete-branches", false, "delete every branch, also with commits that exist nowhere else")
	cmd.MarkFlagsMutuallyExclusive("keep-branches", "delete-branches")

	return cmd
}

func (a *app) remove(ctx context.Context, opts removeOptions) error {
	p, err := a.project(ctx, opts.project)
	if err != nil {
		return err
	}

	plan, err := a.workspaces.PlanRemove(ctx, p, opts.branches, a.env.Dir, workspace.RemoveOptions{
		Force:        opts.force,
		Branches:     opts.branchPolicy(),
		SkipTeardown: opts.noTeardown,
		CanLeave:     a.hasShellIntegration(),
	})
	if err != nil {
		return err
	}

	// The report goes to standard error, and so does the output of the teardown
	// scripts. Standard output stays empty.
	runner := a.runner(a.env.Stderr)

	failed := plan.Execute(ctx, runner, a.newReport(p))

	// A failure in one repository can still delete the worktree that contains the
	// current directory.
	if err := a.leave(plan.ExitDir()); err != nil {
		return err
	}

	if failed != nil {
		return reportedError{failed}
	}

	return nil
}

// leave makes the shell change to dir when the current directory no longer
// exists. It does nothing when dir is empty.
func (a *app) leave(dir string) error {
	if dir == "" {
		return nil
	}

	if _, err := os.Stat(a.env.Dir); !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return a.changeDir(dir)
}

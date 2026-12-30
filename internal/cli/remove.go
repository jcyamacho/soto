package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/workspace"
)

type removeOptions struct {
	project        string
	branches       []string
	force          bool
	keepBranches   bool
	deleteBranches bool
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
		Use:   "remove [-p <project>] [--force] [--keep-branches | --delete-branches] <branch>...",
		Short: "Remove the workspaces of branches",
		Long: "Removes one or more workspaces of one project. After it removes a worktree,\n" +
			"soto deletes the local branch only when no change would be lost.",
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
		Force:    opts.force,
		Branches: opts.branchPolicy(),
	})
	if err != nil {
		return err
	}

	if err := plan.Execute(ctx, newReport(a.env.Stderr, p)); err != nil {
		return reportedError{err}
	}

	return nil
}

package cli

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/workspace"
)

type removeOptions struct {
	project        string
	branches       []string
	merged         bool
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

// branchesUnless requires at least one branch, or none when the option --merged
// is given. merged is the value of that option.
func branchesUnless(merged *bool) cobra.PositionalArgs {
	return func(cmd *cobra.Command, branches []string) error {
		if !*merged {
			return cobra.MinimumNArgs(1)(cmd, branches)
		}

		if len(branches) > 0 {
			return errors.New("--merged selects the workspaces itself, so it accepts no branch")
		}

		return nil
	}
}

func (a *app) removeCommand() *cobra.Command {
	var opts removeOptions

	cmd := &cobra.Command{
		Use:   "remove [-p <project>] [--no-teardown] [--keep-branches | --delete-branches] (--merged | [--force] <branch>...)",
		Short: "Remove the workspaces of branches",
		Long: "Removes one or more workspaces of one project. Before it removes a worktree,\n" +
			"soto runs the teardown script of its repository, and keeps the worktree when\n" +
			"the script fails. For a group project, soto first runs the teardown script of\n" +
			"the group, and keeps the whole workspace when that script fails. After it\n" +
			"removes a worktree, soto deletes the local branch only when no change would be\n" +
			"lost.\n\n" +
			"With shell integration, soto also removes the workspace that contains the\n" +
			"current directory, and then changes to the source repository or to the\n" +
			"workspace root.\n\n" +
			"With --merged, soto fetches the base branches and removes every workspace of\n" +
			"the project that has no uncommitted changes and whose work is merged.",
		Args:                  checkArgs(branchesUnless(&opts.merged)),
		DisableFlagsInUseLine: true,
		ValidArgsFunction: a.completeBranches(&opts.project, func(ctx context.Context, p config.Project) ([]string, error) {
			if opts.merged {
				return nil, nil
			}

			return a.branchesWithWorkspace(ctx, p)
		}),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.branches = args

			return a.remove(cmd.Context(), opts)
		},
	}

	a.projectFlag(cmd, &opts.project)
	cmd.Flags().BoolVar(&opts.merged, "merged", false, "remove every merged workspace of the project")
	cmd.Flags().BoolVar(&opts.force, "force", false, "discard changes, untracked files, and files that soto did not create")
	cmd.Flags().BoolVar(&opts.noTeardown, "no-teardown", false, "do not run teardown scripts")
	cmd.Flags().BoolVar(&opts.keepBranches, "keep-branches", false, "keep every branch")
	cmd.Flags().BoolVar(&opts.deleteBranches, "delete-branches", false, "delete every branch, also with commits that exist nowhere else")
	cmd.MarkFlagsMutuallyExclusive("keep-branches", "delete-branches")
	cmd.MarkFlagsMutuallyExclusive("merged", "force")

	return cmd
}

func (a *app) remove(ctx context.Context, opts removeOptions) error {
	p, err := a.project(ctx, opts.project)
	if err != nil {
		return err
	}

	plan, err := a.planRemove(ctx, p, opts)
	if err != nil {
		return err
	}

	// The report goes to standard error, and so does the output of the teardown
	// scripts. Standard output stays empty.
	runner := a.runner(a.env.Stderr)

	failed := plan.Execute(ctx, runner, newReport(a.stderr, p))

	// A failure in one repository can still delete the worktree that contains the
	// current directory.
	if err := a.leave(plan.ExitDir()); err != nil {
		return err
	}

	if failed != nil {
		return reportedError{failed}
	}

	if plan.Empty() {
		logf(a.env.Stderr, "project %q has no merged workspace", p.ID)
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

func (a *app) planRemove(ctx context.Context, p config.Project, opts removeOptions) (*workspace.RemovePlan, error) {
	removal := workspace.RemoveOptions{
		Force:        opts.force,
		Branches:     opts.branchPolicy(),
		SkipTeardown: opts.noTeardown,
		CanLeave:     a.hasShellIntegration(),
	}

	if !opts.merged {
		return a.workspaces.PlanRemove(ctx, p, opts.branches, a.env.Dir, removal)
	}

	checked := a.showChecking(p)
	plan, err := a.workspaces.PlanRemoveMerged(ctx, p, a.env.Dir, removal)

	checked()

	return plan, suggestByName(err)
}

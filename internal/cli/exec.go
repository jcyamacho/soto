package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

type execOptions struct {
	project string
	// branch is empty when the command runs in the workspace of the current
	// directory.
	branch  string
	command []string
}

func (a *app) execCommand() *cobra.Command {
	var opts execOptions

	cmd := &cobra.Command{
		Use:   "exec [-p <project>] [<branch>] -- <command> [<arg>...]",
		Short: "Run a command in every worktree of a workspace",
		Long: "Runs a command in each worktree of the workspace of <branch>, one after\n" +
			"another. Without <branch>, uses the workspace of the current directory.\n" +
			"The command receives no input. Its standard output goes to standard output,\n" +
			"and its errors and the report of soto go to standard error.",
		Args:                  checkArgs(execArgs),
		DisableFlagsInUseLine: true,
		ValidArgsFunction:     firstArg(a.completeBranches(&opts.project, a.branchesWithWorkspace)),
		RunE: func(cmd *cobra.Command, args []string) error {
			dash := cmd.ArgsLenAtDash()
			if dash == 1 {
				opts.branch = args[0]
			}

			opts.command = args[dash:]

			return a.exec(cmd.Context(), opts)
		},
	}

	a.projectFlag(cmd, &opts.project)

	return cmd
}

// execArgs accepts at most one branch, then "--" and the command.
func execArgs(cmd *cobra.Command, args []string) error {
	dash := cmd.ArgsLenAtDash()

	switch {
	case dash < 0 || dash == len(args):
		return errors.New("pass the command after --")
	case dash > 1:
		return fmt.Errorf("accepts at most one branch before --, received %d", dash)
	case dash == 1 && args[0] == "":
		return errors.New("the branch is empty")
	}

	return nil
}

func (a *app) exec(ctx context.Context, opts execOptions) error {
	p, err := a.project(ctx, opts.project)
	if err != nil {
		return err
	}

	ws, err := a.workspaces.Target(ctx, p, opts.branch, a.env.Dir)
	if err != nil {
		return suggestCreate(err)
	}

	runner := a.runner(a.env.Stdout)

	if err := ws.Exec(ctx, runner, opts.command, newReport(a.env.Stderr, p).executed); err != nil {
		return reportedError{err}
	}

	return nil
}

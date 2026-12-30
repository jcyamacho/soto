package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/workspace"
)

func (a *app) execCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "exec [-p <project>] [<branch>] -- <command> [<arg>...]",
		Short: "Run a command in every worktree of a workspace",
		Long: "Runs a command in each worktree of the workspace of <branch>, one after\n" +
			"another. Without <branch>, uses the workspace of the current directory.\n" +
			"The command receives no input. Its standard output goes to standard output,\n" +
			"and its errors and the report of soto go to standard error.",
		Args:                  checkArgs(execArgs),
		DisableFlagsInUseLine: true,
		ValidArgsFunction:     a.completeBranches(branchesWithWorkspace),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			dash := cmd.ArgsLenAtDash()
			command := args[dash:]

			branch := ""
			if dash == 1 {
				branch = args[0]
			}

			_, projects, err := a.load()
			if err != nil {
				return err
			}

			p, err := a.selectProject(cmd, projects)
			if err != nil {
				return err
			}

			ws, err := workspace.Target(ctx, p, branch, a.env.Dir)
			if err != nil {
				return suggestCreate(err)
			}

			runner := workspace.Runner{Environ: commandEnviron(a.env.Environ), Stdout: a.env.Stdout, Stderr: a.env.Stderr}
			rep := newReport(a.env.Stderr, p)
			ws.Exec(ctx, runner, command, rep.add)

			return rep.err()
		},
	}

	a.addProjectFlag(cmd)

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

// commandEnviron removes SOTO_CD_FILE, which belongs to the shell function. A
// command that wrote to that file would change the directory of the shell.
func commandEnviron(environ []string) []string {
	return slices.DeleteFunc(slices.Clone(environ), func(entry string) bool {
		return strings.HasPrefix(entry, "SOTO_CD_FILE=")
	})
}

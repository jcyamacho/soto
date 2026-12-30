package cli

import (
	"context"

	"github.com/spf13/cobra"
)

type listOptions struct {
	project string
}

func (a *app) listCommand() *cobra.Command {
	var opts listOptions

	cmd := &cobra.Command{
		Use:                   "list [-p <project>]",
		Short:                 "List workspaces",
		Long:                  "Lists workspaces, sorted by project and then by branch. Without -p, the list\ncontains the workspaces of all projects.",
		Args:                  checkArgs(cobra.NoArgs),
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.list(cmd.Context(), opts)
		},
	}

	a.projectFlag(cmd, &opts.project)

	return cmd
}

func (a *app) list(ctx context.Context, opts listOptions) error {
	projects, err := a.projectOrAll(opts.project)
	if err != nil {
		return err
	}

	workspaces, err := a.workspaces.List(ctx, projects)
	if err != nil {
		return err
	}

	rows := [][]string{{"PROJECT", "BRANCH", "STATE", "PATH"}}

	for _, ws := range workspaces {
		state, err := a.workspaces.State(ctx, ws)
		if err != nil {
			return err
		}

		rows = append(rows, []string{ws.Project.ID, ws.Branch, string(state), ws.Dir})
	}

	return writeTable(a.env.Stdout, rows)
}

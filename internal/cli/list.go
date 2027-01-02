package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/workspace"
)

type listOptions struct {
	project string
}

func (a *app) listCommand() *cobra.Command {
	var opts listOptions

	cmd := &cobra.Command{
		Use:                   "list [-p <project>]",
		Short:                 "List workspaces",
		Long:                  "Lists workspaces, sorted by project and then by branch. Without -p, the list\ncontains the workspaces of all projects. A worktree that Git or another tool\nadded is a workspace too.",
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

	workspaces, listErr := a.workspaces.List(ctx, projects)
	statuses := a.workspaces.Statuses(ctx, workspaces)

	// After an interruption, the table would show workspaces as unreadable.
	if err := ctx.Err(); err != nil {
		return err
	}

	var rows [][]span
	errs := []error{listErr}

	for _, status := range statuses {
		ws := status.Workspace
		rows = append(rows, []span{
			{ws.Project.ID, plain},
			{ws.Branch, bold},
			workspaceState(status.State),
			{ws.Dir, faint},
		})
		errs = append(errs, status.Err)
	}

	if err := a.stdout.writeTable([]string{"PROJECT", "BRANCH", "STATE", "PATH"}, rows); err != nil {
		return err
	}

	return errors.Join(errs...)
}

func workspaceState(state workspace.State) span {
	switch state {
	case workspace.StateClean:
		return span{"clean", green}
	case workspace.StateMerged:
		return span{"merged", magenta}
	case workspace.StateDirty:
		return span{"dirty", yellow}
	case workspace.StateIncomplete:
		return span{"incomplete", red}
	case workspace.StateUnreadable:
		return span{"unreadable", red}
	}

	return span{"unknown", plain}
}

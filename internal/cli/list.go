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

	workspaces, listErr := a.workspaces.List(ctx, projects)
	statuses := a.workspaces.Statuses(ctx, workspaces)

	// After an interruption, the table would show workspaces as unreadable.
	if err := ctx.Err(); err != nil {
		return err
	}

	rows := [][]string{{"PROJECT", "BRANCH", "STATE", "PATH"}}
	errs := []error{listErr}

	for _, status := range statuses {
		ws := status.Workspace
		rows = append(rows, []string{ws.Project.ID, ws.Branch, workspaceStateText(status.State), ws.Dir})
		errs = append(errs, status.Err)
	}

	if err := writeTable(a.env.Stdout, rows); err != nil {
		return err
	}

	return errors.Join(errs...)
}

func workspaceStateText(state workspace.State) string {
	switch state {
	case workspace.StateClean:
		return "clean"
	case workspace.StateMerged:
		return "merged"
	case workspace.StateDirty:
		return "dirty"
	case workspace.StateIncomplete:
		return "incomplete"
	case workspace.StateUnreadable:
		return "unreadable"
	}

	return "unknown"
}

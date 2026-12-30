package cli

import (
	"context"
	"slices"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
)

func (a *app) completeProjects(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	projects, err := a.projects()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	var ids []string
	for _, p := range projects.Valid {
		ids = append(ids, p.ID)
	}
	for _, p := range projects.Invalid {
		ids = append(ids, p.ID)
	}

	slices.Sort(ids)

	return ids, cobra.ShellCompDirectiveNoFileComp
}

// completeBranches offers the branches that list returns for the selected
// project, without the ones that the command line already has. project is the
// value of the option -p.
func (a *app) completeBranches(project *string, list func(context.Context, config.Project) ([]string, error)) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		p, err := a.project(cmd.Context(), *project)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		branches, err := list(cmd.Context(), p)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		branches = slices.DeleteFunc(branches, func(branch string) bool { return slices.Contains(args, branch) })

		return branches, cobra.ShellCompDirectiveNoFileComp
	}
}

// firstArg limits a completion to the first argument.
func firstArg(complete cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		return complete(cmd, args, toComplete)
	}
}

func (a *app) branchesWithWorkspace(ctx context.Context, p config.Project) ([]string, error) {
	workspaces, err := a.workspaces.List(ctx, []config.Project{p})
	if err != nil {
		return nil, err
	}

	branches := make([]string, 0, len(workspaces))
	for _, ws := range workspaces {
		branches = append(branches, ws.Branch)
	}

	return branches, nil
}

// branchesWithoutWorkspace returns the local and remote branches that have no
// workspace.
func (a *app) branchesWithoutWorkspace(ctx context.Context, p config.Project) ([]string, error) {
	used, err := a.branchesWithWorkspace(ctx, p)
	if err != nil {
		return nil, err
	}

	branches, err := a.workspaces.Branches(ctx, p)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(branches, func(branch string) bool { return slices.Contains(used, branch) }), nil
}

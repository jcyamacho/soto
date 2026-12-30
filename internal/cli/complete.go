package cli

import (
	"context"
	"slices"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
	"github.com/jcyamacho/soto/internal/workspace"
)

type branchFilter int

const (
	branchesWithWorkspace branchFilter = iota
	branchesWithoutWorkspace
)

func (a *app) completeProjects(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	_, projects, err := a.load()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	ids := make([]string, 0, len(projects))
	for _, p := range projects {
		ids = append(ids, p.ID)
	}

	return ids, cobra.ShellCompDirectiveNoFileComp
}

// completeBranches offers the branches of the selected project that have a
// workspace, or the local and remote branches that have none.
func (a *app) completeBranches(filter branchFilter) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		// Only remove takes more than one branch.
		if len(args) > 0 && cmd.Name() != "remove" {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		branches, err := a.branches(cmd, filter)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		branches = slices.DeleteFunc(branches, func(branch string) bool { return slices.Contains(args, branch) })

		return branches, cobra.ShellCompDirectiveNoFileComp
	}
}

func (a *app) branches(cmd *cobra.Command, filter branchFilter) ([]string, error) {
	ctx := cmd.Context()

	_, projects, err := a.load()
	if err != nil {
		return nil, err
	}

	id, _ := cmd.Flags().GetString("project")

	p, err := workspace.Select(ctx, projects, id, a.env.Dir)
	if err != nil {
		return nil, err
	}

	workspaces, err := workspace.List(ctx, projects, []config.Project{p})
	if err != nil {
		return nil, err
	}

	var used []string
	for _, ws := range workspaces {
		used = append(used, ws.Branch)
	}

	if filter == branchesWithWorkspace {
		return used, nil
	}

	all, err := repositoryBranches(ctx, projects, p)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(all, func(branch string) bool { return slices.Contains(used, branch) }), nil
}

// repositoryBranches returns the local and remote branch names of every
// repository of the project, sorted and without duplicates.
func repositoryBranches(ctx context.Context, projects config.Projects, p config.Project) ([]string, error) {
	repos, err := projects.Repositories(p)
	if err != nil {
		return nil, err
	}

	var all []string
	for _, repo := range repos {
		remote, err := workspace.Remote(ctx, repo)
		if err != nil {
			return nil, err
		}

		local, onRemote, err := git.Repo{Dir: repo.Path}.Branches(ctx, remote)
		if err != nil {
			return nil, err
		}

		all = append(all, local...)
		all = append(all, onRemote...)
	}

	slices.Sort(all)

	return slices.Compact(all), nil
}

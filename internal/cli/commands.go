package cli

import (
	"context"
	"errors"
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/workspace"
)

func (a *app) createCommand() *cobra.Command {
	var opts workspace.CreateOptions
	var noSetup bool

	cmd := &cobra.Command{
		Use:   "create [-p <project>] [--base <ref>] [--no-fetch] [--no-setup] <branch>",
		Short: "Create the workspace of a branch, or complete it",
		Long: "Creates the workspace for <branch>, or completes it if part of it exists.\n" +
			"Inside a Git repository that is not registered, create registers it first.",
		Args:                  cobra.ExactArgs(1),
		DisableFlagsInUseLine: true,
		ValidArgsFunction:     a.completeBranches(branchesWithoutWorkspace),
		RunE: a.run(func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			opts.Branch = args[0]

			cfg, projects, err := a.load()
			if err != nil {
				return err
			}

			p, err := a.selectOrRegister(cmd, cfg, projects)
			if err != nil {
				return err
			}

			plan, errs := workspace.PlanCreate(ctx, projects, p, opts)
			if len(errs) > 0 {
				return a.reportErrors(errs)
			}

			if !plan.Execute(ctx, a.env.Stderr, noSetup) {
				return errReported
			}

			return a.arrive(plan.Dir)
		}),
	}

	addProjectFlag(a, cmd)
	cmd.Flags().StringVar(&opts.Base, "base", "", "ref that a new branch starts from")
	cmd.Flags().BoolVar(&opts.NoFetch, "no-fetch", false, "do not contact the remote")
	cmd.Flags().BoolVar(&noSetup, "no-setup", false, "do not run setup scripts")

	return cmd
}

func (a *app) switchCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "switch [-p <project>] [<branch>]",
		Short: "Change to the workspace of a branch",
		Long: "With <branch>, changes to the workspace directory of that branch.\n" +
			"Without <branch>, opens a picker of every workspace and source repository.",
		Args:                  cobra.MaximumNArgs(1),
		DisableFlagsInUseLine: true,
		ValidArgsFunction:     a.completeBranches(branchesWithWorkspace),
		RunE: a.run(func(cmd *cobra.Command, args []string) error {
			cfg, projects, err := a.load()
			if err != nil {
				return err
			}

			if len(args) == 0 {
				return a.pickDestination(cmd, cfg, projects)
			}

			p, err := a.selectProject(cmd, projects)
			if err != nil {
				return err
			}

			ws, found, err := workspace.Find(cmd.Context(), projects, p, args[0])
			if err != nil {
				return err
			}

			if !found {
				return fmt.Errorf("the workspace %q of project %q does not exist; create it with: soto create -p %s %s", args[0], p.ID, p.ID, args[0])
			}

			return a.arrive(ws.Dir)
		}),
	}

	addProjectFlag(a, cmd)

	return cmd
}

// destination is one entry of the picker.
type destination struct {
	project string
	name    string
	dir     string
}

func (a *app) pickDestination(cmd *cobra.Command, cfg *config.Config, projects config.Projects) error {
	// An agent or a script has no terminal, and must pass the branch.
	if a.env.Pick == nil {
		return usageErrorf("switch without a branch opens a picker, which needs a terminal; pass the branch")
	}

	ctx := cmd.Context()

	selected, err := a.projectsOfFlag(cmd, projects)
	if err != nil {
		return err
	}

	destinations, err := listDestinations(ctx, projects, selected)
	if err != nil {
		return err
	}

	if len(destinations) == 0 {
		return errors.New("there is no workspace or source repository to switch to")
	}

	index, err := a.env.Pick(ctx, destinationLabels(cfg, destinations))
	if errors.Is(err, ErrPickAborted) {
		return errReported
	}
	if err != nil {
		return err
	}

	return a.arrive(destinations[index].dir)
}

// projectsOfFlag returns the project of the -p option, or every valid project
// when the option is absent.
func (a *app) projectsOfFlag(cmd *cobra.Command, projects config.Projects) ([]config.Project, error) {
	if id, _ := cmd.Flags().GetString("project"); id != "" {
		p, err := projects.Get(id)

		return []config.Project{p}, err
	}

	var valid []config.Project
	for _, p := range projects {
		if p.Err == nil && membersAreValid(projects, p) {
			valid = append(valid, p)
		}
	}

	return valid, nil
}

func membersAreValid(projects config.Projects, p config.Project) bool {
	_, err := projects.Repositories(p)

	return err == nil
}

func listDestinations(ctx context.Context, projects config.Projects, selected []config.Project) ([]destination, error) {
	workspaces, err := workspace.List(ctx, projects, selected)
	if err != nil {
		return nil, err
	}

	var destinations []destination
	for _, ws := range workspaces {
		destinations = append(destinations, destination{project: ws.Project.ID, name: ws.Branch, dir: ws.Dir})
	}

	for _, p := range selected {
		if !p.IsGroup() {
			destinations = append(destinations, destination{project: p.ID, name: "(source)", dir: p.Path})
		}
	}

	return destinations, nil
}

func destinationLabels(cfg *config.Config, destinations []destination) []string {
	projectWidth, nameWidth := 0, 0
	for _, d := range destinations {
		projectWidth = max(projectWidth, len(d.project))
		nameWidth = max(nameWidth, len(d.name))
	}

	labels := make([]string, 0, len(destinations))
	for _, d := range destinations {
		labels = append(labels, fmt.Sprintf("%-*s  %-*s  %s", projectWidth, d.project, nameWidth, d.name, cfg.Tilde(d.dir)))
	}

	return labels
}

func (a *app) removeCommand() *cobra.Command {
	var opts workspace.RemoveOptions
	var keep, remove bool

	cmd := &cobra.Command{
		Use:   "remove [-p <project>] [--force] [--keep-branches | --delete-branches] <branch>...",
		Short: "Remove the workspaces of branches",
		Long: "Removes one or more workspaces of one project. After it removes a worktree,\n" +
			"soto deletes the local branch only when no change would be lost.",
		Args:                  cobra.MinimumNArgs(1),
		DisableFlagsInUseLine: true,
		ValidArgsFunction:     a.completeBranches(branchesWithWorkspace),
		RunE: a.run(func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()

			switch {
			case keep:
				opts.Branches = workspace.BranchesKeep
			case remove:
				opts.Branches = workspace.BranchesDelete
			}

			_, projects, err := a.load()
			if err != nil {
				return err
			}

			p, err := a.selectProject(cmd, projects)
			if err != nil {
				return err
			}

			plan, errs := workspace.PlanRemove(ctx, projects, p, args, a.env.Dir, opts)
			if len(errs) > 0 {
				return a.reportErrors(errs)
			}

			if !plan.Execute(ctx, a.env.Stderr) {
				return errReported
			}

			return nil
		}),
	}

	addProjectFlag(a, cmd)
	cmd.Flags().BoolVar(&opts.Force, "force", false, "discard changes, untracked files, and files that soto did not create")
	cmd.Flags().BoolVar(&keep, "keep-branches", false, "keep every branch")
	cmd.Flags().BoolVar(&remove, "delete-branches", false, "delete every branch, also with commits that exist nowhere else")
	cmd.MarkFlagsMutuallyExclusive("keep-branches", "delete-branches")

	return cmd
}

func (a *app) listCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:                   "list [-p <project>]",
		Short:                 "List workspaces",
		Long:                  "Lists workspaces, sorted by project and then by branch. Without -p, the list\ncontains the workspaces of all projects.",
		Args:                  cobra.NoArgs,
		DisableFlagsInUseLine: true,
		RunE: a.run(func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()

			_, projects, err := a.load()
			if err != nil {
				return err
			}

			selected, err := a.projectsOfFlag(cmd, projects)
			if err != nil {
				return err
			}

			workspaces, err := workspace.List(ctx, projects, selected)
			if err != nil {
				return err
			}

			table := tabwriter.NewWriter(a.env.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(table, "PROJECT\tBRANCH\tSTATE\tPATH")

			for _, ws := range workspaces {
				state, err := ws.State(ctx)
				if err != nil {
					return err
				}

				fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", ws.Project.ID, ws.Branch, state, ws.Dir)
			}

			return table.Flush()
		}),
	}

	addProjectFlag(a, cmd)

	return cmd
}

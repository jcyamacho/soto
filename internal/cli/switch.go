package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/workspace"
)

type switchOptions struct {
	project string
	// branch is empty when the user picks the destination.
	branch string
}

func (a *app) switchCommand() *cobra.Command {
	var opts switchOptions

	cmd := &cobra.Command{
		Use:   "switch [-p <project>] [<branch>]",
		Short: "Change to the workspace of a branch",
		Long: "With <branch>, changes to the workspace directory of that branch.\n" +
			"Without <branch>, opens a picker of every workspace and source repository.",
		Args:                  checkArgs(cobra.MaximumNArgs(1)),
		DisableFlagsInUseLine: true,
		ValidArgsFunction:     firstArg(a.completeBranches(&opts.project, a.branchesWithWorkspace)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return a.pick(cmd.Context(), opts)
			}

			opts.branch = args[0]

			return a.switchTo(cmd.Context(), opts)
		},
	}

	a.projectFlag(cmd, &opts.project)

	return cmd
}

func (a *app) switchTo(ctx context.Context, opts switchOptions) error {
	p, err := a.project(ctx, opts.project)
	if err != nil {
		return err
	}

	ws, err := a.workspaces.Find(ctx, p, opts.branch)
	if err != nil {
		return suggestCreate(err)
	}

	return a.arrive(ws.Dir)
}

// destination is one entry of the picker.
type destination struct {
	project string
	name    string
	dir     string
}

func (a *app) pick(ctx context.Context, opts switchOptions) error {
	// An agent or a script has no terminal, and must pass the branch.
	if a.env.Pick == nil {
		return usageErrorf("switch without a branch opens a picker, which needs a terminal; pass the branch")
	}

	projects, err := a.projectOrAll(opts.project)
	if err != nil {
		return err
	}

	workspaces, err := a.workspaces.List(ctx, projects)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		// The user can still change to a workspace of another project.
		printError(a.env.Stderr, err)
	}

	destinations := listDestinations(workspaces, projects)
	if len(destinations) == 0 {
		return errors.New("there is no workspace or source repository to switch to")
	}

	index, err := a.env.Pick(ctx, destinationLabels(destinations, a.env.Home))
	if err != nil {
		return err
	}

	return a.arrive(destinations[index].dir)
}

// listDestinations returns the workspaces and then the source repositories of the
// projects.
func listDestinations(workspaces []workspace.Workspace, projects []config.Project) []destination {
	var destinations []destination
	for _, ws := range workspaces {
		destinations = append(destinations, destination{project: ws.Project.ID, name: ws.Branch, dir: ws.Dir})
	}

	for _, p := range projects {
		if repo, ok := p.Repository(); ok {
			destinations = append(destinations, destination{project: p.ID, name: "(source)", dir: repo.Path})
		}
	}

	return destinations
}

func destinationLabels(destinations []destination, home string) []string {
	projectWidth, nameWidth := 0, 0
	for _, d := range destinations {
		projectWidth = max(projectWidth, len(d.project))
		nameWidth = max(nameWidth, len(d.name))
	}

	labels := make([]string, 0, len(destinations))
	for _, d := range destinations {
		labels = append(labels, fmt.Sprintf("%-*s  %-*s  %s", projectWidth, d.project, nameWidth, d.name, config.Tilde(d.dir, home)))
	}

	return labels
}

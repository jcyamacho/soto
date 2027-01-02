package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/picker"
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
			"Without <branch>, opens a picker of every workspace and source repository. A\n" +
			"panel shows the changes and the last commits of the current one.",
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

	if err := ws.CheckDir(); err != nil {
		return err
	}

	return a.arrive(ws.Dir)
}

// destination is one entry of the picker.
type destination struct {
	project string
	dir     string
	// workspace is nil for a source repository.
	workspace *workspace.Workspace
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
		printError(a.stderr, err)
	}

	destinations := listDestinations(workspaces, projects)
	if len(destinations) == 0 {
		return errors.New("there is no workspace or source repository to switch to")
	}

	index, err := a.env.Pick(ctx, pickerItems(destinations), func(ctx context.Context, index int) picker.Detail {
		return a.describe(ctx, destinations[index])
	})
	if err != nil {
		return err
	}

	chosen := destinations[index]
	if chosen.workspace != nil {
		if err := chosen.workspace.CheckDir(); err != nil {
			return err
		}
	}

	return a.arrive(chosen.dir)
}

// listDestinations returns the workspaces and then the source repositories of the
// projects.
func listDestinations(workspaces []workspace.Workspace, projects []config.Project) []destination {
	var destinations []destination
	for _, ws := range workspaces {
		destinations = append(destinations, destination{project: ws.Project.ID, dir: ws.Dir, workspace: &ws})
	}

	for _, p := range projects {
		if repo, ok := p.Repository(); ok {
			destinations = append(destinations, destination{project: p.ID, dir: repo.Path})
		}
	}

	return destinations
}

func pickerItems(destinations []destination) []picker.Item {
	items := make([]picker.Item, 0, len(destinations))
	for _, d := range destinations {
		if d.workspace == nil {
			items = append(items, picker.Item{Section: "Repositories", Project: d.project})

			continue
		}

		items = append(items, picker.Item{Section: "Workspaces", Project: d.project, Branch: d.workspace.Branch})
	}

	return items
}

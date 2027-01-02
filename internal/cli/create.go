package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/workspace"
)

type createOptions struct {
	project string
	branch  string
	base    string
	noFetch bool
	setup   bool
	noSetup bool
}

func (o createOptions) setupPolicy() workspace.SetupPolicy {
	switch {
	case o.setup:
		return workspace.SetupAllWorktrees
	case o.noSetup:
		return workspace.SetupNone
	}

	return workspace.SetupNewWorktrees
}

func (a *app) createCommand() *cobra.Command {
	var opts createOptions

	cmd := &cobra.Command{
		Use:   "create [-p <project>] [--base <ref>] [--no-fetch] [--setup | --no-setup] <branch>",
		Short: "Create the workspace of a branch, or complete it",
		Long: "Creates the workspace for <branch>, or completes it if part of it exists.\n" +
			"Inside a Git repository that is not registered, create registers it first.",
		Args:                  checkArgs(cobra.ExactArgs(1)),
		DisableFlagsInUseLine: true,
		ValidArgsFunction:     firstArg(a.completeBranches(&opts.project, a.branchesWithoutWorkspace)),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.branch = args[0]

			return a.create(cmd.Context(), opts)
		},
	}

	a.projectFlag(cmd, &opts.project)
	cmd.Flags().StringVar(&opts.base, "base", "", "ref that a new branch starts from")
	cmd.Flags().BoolVar(&opts.noFetch, "no-fetch", false, "do not contact the remote")
	cmd.Flags().BoolVar(&opts.setup, "setup", false, "run setup scripts also in a workspace that exists")
	cmd.Flags().BoolVar(&opts.noSetup, "no-setup", false, "do not run setup scripts")
	cmd.MarkFlagsMutuallyExclusive("setup", "no-setup")

	return cmd
}

func (a *app) create(ctx context.Context, opts createOptions) error {
	p, err := a.projectOrRegister(ctx, opts.project)
	if err != nil {
		return err
	}

	checked := a.showChecking(p)
	plan, err := a.workspaces.PlanCreate(ctx, p, opts.branch, workspace.CreateOptions{
		Base:    opts.base,
		NoFetch: opts.noFetch,
		Setup:   opts.setupPolicy(),
	})

	checked()

	if err != nil {
		return err
	}

	// Standard output carries only the workspace path, so the output of the
	// setup scripts goes to standard error.
	runner := a.runner(a.env.Stderr)

	if err := plan.Execute(ctx, runner, newReport(a.stderr, p)); err != nil {
		return reportedError{err}
	}

	return a.arrive(plan.Dir)
}

// projectOrRegister returns the project like the method project, and registers
// the repository of the current directory when no project has it.
func (a *app) projectOrRegister(ctx context.Context, id string) (config.Project, error) {
	store, err := a.store()
	if err != nil {
		return config.Project{}, err
	}

	p, registered, err := a.workspaces.SelectOrAddProject(ctx, store, id, a.env.Dir)
	if err != nil {
		return config.Project{}, suggestProject(err)
	}

	if registered {
		a.reportRegistered(p)
	}

	return p, nil
}

package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/workspace"
)

type createOptions struct {
	project string
	branch  string
	plan    workspace.CreateOptions
}

func (a *app) createCommand() *cobra.Command {
	var opts createOptions

	cmd := &cobra.Command{
		Use:   "create [-p <project>] [--base <ref>] [--no-fetch] [--no-setup] <branch>",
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
	cmd.Flags().StringVar(&opts.plan.Base, "base", "", "ref that a new branch starts from")
	cmd.Flags().BoolVar(&opts.plan.NoFetch, "no-fetch", false, "do not contact the remote")
	cmd.Flags().BoolVar(&opts.plan.NoSetup, "no-setup", false, "do not run setup scripts")

	return cmd
}

func (a *app) create(ctx context.Context, opts createOptions) error {
	p, err := a.projectOrRegister(ctx, opts.project)
	if err != nil {
		return err
	}

	plan, err := a.workspaces.PlanCreate(ctx, p, opts.branch, opts.plan)
	if err != nil {
		return err
	}

	// Standard output carries only the workspace path, so the output of the
	// setup scripts goes to standard error.
	runner := a.runner(a.env.Stderr)

	if err := plan.Execute(ctx, runner, newReport(a.env.Stderr, p)); err != nil {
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

	if errors.Is(err, workspace.ErrNotRepository) {
		return config.Project{}, fmt.Errorf("the current directory is not inside a workspace or a Git repository; pass -p <project>\n%w", err)
	}

	if failed, ok := errors.AsType[*workspace.RegisterError](err); ok {
		return config.Project{}, fmt.Errorf("cannot register %s: %w\nregister it under another id with: soto project add --id <id> %s",
			config.Tilde(failed.Path, a.env.Home), failed.Err, failed.Path)
	}

	if err != nil {
		return config.Project{}, err
	}

	if registered {
		a.reportRegistered(p)
	}

	return p, nil
}

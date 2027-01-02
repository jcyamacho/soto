package cli

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/workspace"
)

func (a *app) projectCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Register and inspect projects",
		Args:  cobra.ArbitraryArgs,
		RunE:  helpOrUnknown,
	}

	cmd.AddCommand(
		a.projectAddCommand(),
		a.projectListCommand(),
		a.projectScriptCommand("setup", workspace.AddSetupScript, config.Project.SetupScript),
		a.projectScriptCommand("teardown", workspace.AddTeardownScript, config.Project.TeardownScript),
	)

	return cmd
}

type projectAddOptions struct {
	id string
	// path is a directory of the repository, or empty for the current
	// directory.
	path string
	// members are the ids of a group project, and empty for a repository
	// project.
	members []string
}

func (a *app) projectAddCommand() *cobra.Command {
	var opts projectAddOptions

	cmd := &cobra.Command{
		Use: "add [--id <id>] [<path>]\n" +
			"  soto project add --id <id> --member <id> [--member <id>]...",
		Short: "Register a repository project or a group project",
		Long: "The first form registers the repository at <path> as a repository project.\n" +
			"<path> defaults to the current directory, and --id defaults to the directory name.\n" +
			"The second form registers a group project of registered repository projects.\n" +
			"It also creates the directory \"files\" of the group project. soto links the files\n" +
			"in that directory into every workspace of the group project.",
		Args:                  checkArgs(cobra.MaximumNArgs(1)),
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				opts.path = args[0]
			}

			return a.addProject(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.id, "id", "", "id of the new project")
	cmd.Flags().StringArrayVar(&opts.members, "member", nil, "id of a repository project that the group contains")
	_ = cmd.RegisterFlagCompletionFunc("member", a.completeProjects)

	return cmd
}

func (a *app) addProject(ctx context.Context, opts projectAddOptions) error {
	switch {
	case len(opts.members) == 0:
		return a.addRepository(ctx, opts)
	case opts.path != "":
		return usageErrorf("a group project has members and no path")
	case opts.id == "":
		return usageErrorf("a group project needs --id")
	}

	return a.addGroup(opts)
}

func (a *app) addRepository(ctx context.Context, opts projectAddOptions) error {
	store, err := a.store()
	if err != nil {
		return err
	}

	dir := opts.path
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(a.env.Dir, dir)
	}

	p, err := a.workspaces.AddRepository(ctx, store, opts.id, dir)
	if err != nil {
		return err
	}

	a.reportRegistered(p)

	return nil
}

// reportRegistered reports a new repository project.
func (a *app) reportRegistered(p config.Project) {
	repo, _ := p.Repository()

	logf(a.env.Stderr, "registered project %q at %s", p.ID, config.Tilde(repo.Path, a.env.Home))
}

func (a *app) addGroup(opts projectAddOptions) error {
	store, err := a.store()
	if err != nil {
		return err
	}

	p, err := store.AddGroup(opts.id, opts.members)
	if err != nil {
		return err
	}

	logf(a.env.Stderr, "registered project %q with members %s", p.ID, strings.Join(opts.members, ", "))
	logf(a.env.Stderr, "soto links the files in %s into every workspace of the project", config.Tilde(p.FilesDir(), a.env.Home))

	return nil
}

func (a *app) projectListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the registered projects",
		Args:  checkArgs(cobra.NoArgs),
		RunE:  func(cmd *cobra.Command, _ []string) error { return a.listProjects(cmd.Context()) },
	}
}

func (a *app) listProjects(ctx context.Context) error {
	projects, err := a.projects()
	if err != nil {
		return err
	}

	statuses := a.workspaces.ProjectStatuses(ctx, projects)

	// After an interruption, the table would show projects as unusable.
	if err := ctx.Err(); err != nil {
		return err
	}

	var rows [][]span

	for _, status := range statuses {
		form, source := projectSource(status)
		rows = append(rows, []span{
			{status.ID, bold},
			{form, plain},
			{source, faint},
			projectState(status.State),
		})
	}

	if err := a.stdout.writeTable([]string{"PROJECT", "FORM", "SOURCE", "STATE"}, rows); err != nil {
		return err
	}

	for _, status := range statuses {
		if status.Err != nil {
			a.stderr.errorf("%v", status.Err)
		}
	}

	return nil
}

// projectSource returns the columns FORM and SOURCE of the project list.
func projectSource(status workspace.ProjectStatus) (form, source string) {
	if status.State == workspace.ProjectInvalid {
		return "-", "-"
	}

	if repo, ok := status.Project.Repository(); ok {
		return "repository", repo.Path
	}

	ids := make([]string, 0, len(status.Project.Repos))
	for _, member := range status.Project.Repos {
		ids = append(ids, member.ID)
	}

	return "group", strings.Join(ids, ",")
}

func projectState(state workspace.ProjectState) span {
	switch state {
	case workspace.ProjectOK:
		return span{"ok", green}
	case workspace.ProjectMissing:
		return span{"missing", yellow}
	case workspace.ProjectUnusable:
		return span{"unusable", red}
	case workspace.ProjectInvalid:
		return span{"invalid", red}
	}

	return span{"unknown", plain}
}

type projectScriptOptions struct {
	project string
}

// projectScriptCommand defines the command that edits one script of a project.
// name is the name of the command and of the script, add creates a missing
// script, and path returns its place.
func (a *app) projectScriptCommand(name string, add func(config.Project) error, path func(config.Project) string) *cobra.Command {
	var opts projectScriptOptions

	cmd := &cobra.Command{
		Use:   name + " [-p <project>]",
		Short: "Edit the " + name + " script of a project",
		Long: "Opens the " + name + " script of a project in the editor named by $VISUAL or\n" +
			"$EDITOR. If the script does not exist, soto first creates it from a template\n" +
			"and makes it executable.",
		Args:                  checkArgs(cobra.NoArgs),
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := a.project(cmd.Context(), opts.project)
			if err != nil {
				return err
			}

			if err := add(p); err != nil {
				return err
			}

			return a.edit(cmd.Context(), path(p))
		},
	}

	a.projectFlag(cmd, &opts.project)

	return cmd
}

// edit opens a file or a directory in the editor of the user.
func (a *app) edit(ctx context.Context, path string) error {
	editor := cmp.Or(a.env.getenv("VISUAL"), a.env.getenv("EDITOR"))
	if editor == "" {
		return fmt.Errorf("set $VISUAL or $EDITOR to edit %s", path)
	}

	runner := a.runner(a.env.Stdout)
	runner.Stdin = a.env.Stdin

	// The shell splits the editor setting, which can contain options such as
	// "code --wait". With exec, the editor replaces the shell and gets the
	// signal that ends it. With env, the setting can start with a variable.
	command := "exec env " + editor + ` "$1"`
	if err := runner.Run(ctx, a.env.Dir, nil, "sh", "-c", command, "sh", path); err != nil {
		return fmt.Errorf("editor %q: %w", editor, err)
	}

	return nil
}

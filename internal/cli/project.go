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

	cmd.AddCommand(a.projectAddCommand(), a.projectListCommand(), a.projectSetupCommand(), a.projectTeardownCommand())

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
			"The second form registers a group project of registered repository projects.",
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

	rows := [][]string{{"PROJECT", "FORM", "SOURCE", "STATE"}}

	for _, status := range statuses {
		form, source := projectSource(status)
		rows = append(rows, []string{status.ID, form, source, projectStateText(status.State)})
	}

	if err := writeTable(a.env.Stdout, rows); err != nil {
		return err
	}

	for _, status := range statuses {
		if status.Err != nil {
			logf(a.env.Stderr, "soto: %v", status.Err)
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

func projectStateText(state workspace.ProjectState) string {
	switch state {
	case workspace.ProjectOK:
		return "ok"
	case workspace.ProjectMissing:
		return "missing"
	case workspace.ProjectUnusable:
		return "unusable"
	case workspace.ProjectInvalid:
		return "invalid"
	}

	return "unknown"
}

type projectSetupOptions struct {
	project string
}

func (a *app) projectSetupCommand() *cobra.Command {
	var opts projectSetupOptions

	cmd := &cobra.Command{
		Use:   "setup [-p <project>]",
		Short: "Edit the setup script of a repository project",
		Long: "Opens the setup script of a repository project in the editor named by\n" +
			"$VISUAL or $EDITOR. If the script does not exist, soto first creates it\n" +
			"from a template and makes it executable.",
		Args:                  checkArgs(cobra.NoArgs),
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.editSetup(cmd.Context(), opts)
		},
	}

	a.projectFlag(cmd, &opts.project)

	return cmd
}

func (a *app) editSetup(ctx context.Context, opts projectSetupOptions) error {
	repo, err := a.repositoryWithScripts(ctx, opts.project)
	if err != nil {
		return err
	}

	if err := workspace.AddSetupScript(repo); err != nil {
		return err
	}

	return a.edit(ctx, repo.SetupScript())
}

type projectTeardownOptions struct {
	project string
}

func (a *app) projectTeardownCommand() *cobra.Command {
	var opts projectTeardownOptions

	cmd := &cobra.Command{
		Use:   "teardown [-p <project>]",
		Short: "Edit the teardown script of a repository project",
		Long: "Opens the teardown script of a repository project in the editor named by\n" +
			"$VISUAL or $EDITOR. If the script does not exist, soto first creates it\n" +
			"from a template and makes it executable.",
		Args:                  checkArgs(cobra.NoArgs),
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.editTeardown(cmd.Context(), opts)
		},
	}

	a.projectFlag(cmd, &opts.project)

	return cmd
}

func (a *app) editTeardown(ctx context.Context, opts projectTeardownOptions) error {
	repo, err := a.repositoryWithScripts(ctx, opts.project)
	if err != nil {
		return err
	}

	if err := workspace.AddTeardownScript(repo); err != nil {
		return err
	}

	return a.edit(ctx, repo.TeardownScript())
}

// repositoryWithScripts returns the repository of a repository project. It fails
// for a group project, which has no scripts of its own.
func (a *app) repositoryWithScripts(ctx context.Context, id string) (config.Repository, error) {
	p, err := a.project(ctx, id)
	if err != nil {
		return config.Repository{}, err
	}

	repo, ok := p.Repository()
	if !ok {
		return config.Repository{}, fmt.Errorf("project %q is a group project, and only a repository project has setup and teardown scripts", p.ID)
	}

	return repo, nil
}

func (a *app) edit(ctx context.Context, file string) error {
	editor := cmp.Or(a.env.getenv("VISUAL"), a.env.getenv("EDITOR"))
	if editor == "" {
		return fmt.Errorf("set $VISUAL or $EDITOR to edit %s", file)
	}

	runner := a.runner(a.env.Stdout)
	runner.Stdin = a.env.Stdin

	// The shell splits the editor setting, which can contain options such as
	// "code --wait".
	if err := runner.Run(ctx, a.env.Dir, nil, "sh", "-c", editor+` "$1"`, "sh", file); err != nil {
		return fmt.Errorf("editor %q: %w", editor, err)
	}

	return nil
}

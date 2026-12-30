package cli

import (
	"cmp"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
)

//go:embed setup.sh
var setupTemplate []byte

func (a *app) projectCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Register and inspect projects",
		Args:  cobra.ArbitraryArgs,
		RunE:  helpOrUnknown,
	}

	cmd.AddCommand(a.projectAddCommand(), a.projectListCommand(), a.projectSetupCommand())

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
		RunE:  func(*cobra.Command, []string) error { return a.listProjects() },
	}
}

func (a *app) listProjects() error {
	projects, err := a.projects()
	if err != nil {
		return err
	}

	rows := [][]string{{"PROJECT", "FORM", "SOURCE", "STATE"}}

	for _, p := range projects.Valid {
		rows = append(rows, projectRow(p))
	}

	for _, p := range projects.Invalid {
		rows = append(rows, []string{p.ID, "-", "-", "invalid"})
	}

	slices.SortFunc(rows[1:], func(a, b []string) int { return cmp.Compare(a[0], b[0]) })

	if err := writeTable(a.env.Stdout, rows); err != nil {
		return err
	}

	for _, invalid := range projects.Invalid {
		logf(a.env.Stderr, "soto: %v", invalid)
	}

	return nil
}

// projectRow returns the row of a valid project in the project list.
func projectRow(p config.Project) []string {
	repo, ok := p.Repository()
	if !ok {
		ids := make([]string, 0, len(p.Repos))
		for _, member := range p.Repos {
			ids = append(ids, member.ID)
		}

		return []string{p.ID, "group", strings.Join(ids, ","), "ok"}
	}

	state := "ok"
	if _, err := os.Stat(repo.Path); err != nil {
		state = "missing"
	}

	return []string{p.ID, "repository", repo.Path, state}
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
	p, err := a.project(ctx, opts.project)
	if err != nil {
		return err
	}

	repo, ok := p.Repository()
	if !ok {
		return fmt.Errorf("project %q is a group project, and only a repository project has a setup script", p.ID)
	}

	script := repo.SetupScript()

	if _, err := os.Stat(script); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(script, setupTemplate, 0o755); err != nil {
			return err
		}
	}

	return a.edit(ctx, script)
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

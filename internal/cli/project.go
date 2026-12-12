package cli

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/workspace"
)

//go:embed setup.sh
var setupTemplate []byte

func (a *app) projectCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Register and inspect projects",
		Args:  cobra.ArbitraryArgs,
		RunE:  a.run(helpOrUnknown),
	}

	cmd.AddCommand(a.projectAddCommand(), a.projectListCommand(), a.projectSetupCommand())

	return cmd
}

func (a *app) projectAddCommand() *cobra.Command {
	var id string
	var members []string

	cmd := &cobra.Command{
		Use: "add [--id <id>] [<path>]\n" +
			"  soto project add --id <id> --member <id> [--member <id>]...",
		Short: "Register a repository project or a group project",
		Long: "The first form registers the repository at <path> as a repository project.\n" +
			"<path> defaults to the current directory, and --id defaults to the directory name.\n" +
			"The second form registers a group project of registered repository projects.",
		Args:                  cobra.MaximumNArgs(1),
		DisableFlagsInUseLine: true,
		RunE: a.run(func(cmd *cobra.Command, args []string) error {
			cfg, projects, err := a.load()
			if err != nil {
				return err
			}

			if len(members) > 0 {
				switch {
				case len(args) > 0:
					return usageErrorf("a group project has members and no path")
				case id == "":
					return usageErrorf("a group project needs --id")
				}

				return a.addGroup(cfg, projects, id, members)
			}

			dir := a.env.Dir
			if len(args) > 0 {
				dir = absolute(a.env.Dir, args[0])
			}

			source, err := workspace.SourceRepository(cmd.Context(), cfg, dir)
			if err != nil {
				return err
			}

			if id == "" {
				id = filepath.Base(source)
			}

			p, err := cfg.AddRepository(id, source)
			if err != nil {
				return err
			}

			fmt.Fprintf(a.env.Stderr, "registered project %q at %s\n", p.ID, cfg.Tilde(p.Path))

			return nil
		}),
	}

	cmd.Flags().StringVar(&id, "id", "", "id of the new project")
	cmd.Flags().StringArrayVar(&members, "member", nil, "id of a repository project that the group contains")
	_ = cmd.RegisterFlagCompletionFunc("member", a.completeProjects)

	return cmd
}

func absolute(base, path string) string {
	if filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(base, path)
}

func (a *app) addGroup(cfg *config.Config, projects config.Projects, id string, members []string) error {
	seen := map[string]bool{}

	for _, member := range members {
		p, err := projects.Get(member)

		switch {
		case err != nil:
			return err
		case p.IsGroup():
			return fmt.Errorf("member %q is a group project, and a member must be a repository project", member)
		case seen[member]:
			return fmt.Errorf("member %q is listed twice", member)
		}

		seen[member] = true
	}

	p, err := cfg.AddGroup(id, members)
	if err != nil {
		return err
	}

	fmt.Fprintf(a.env.Stderr, "registered project %q with members %s\n", p.ID, strings.Join(p.Members, ", "))

	return nil
}

func (a *app) projectListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the registered projects",
		Args:  cobra.NoArgs,
		RunE: a.run(func(cmd *cobra.Command, _ []string) error {
			_, projects, err := a.load()
			if err != nil {
				return err
			}

			table := tabwriter.NewWriter(a.env.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(table, "PROJECT\tFORM\tSOURCE\tSTATE")

			for _, p := range projects {
				form, source, state := describeProject(p)
				fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", p.ID, form, source, state)
			}

			if err := table.Flush(); err != nil {
				return err
			}

			for _, p := range projects {
				if p.Err != nil {
					fmt.Fprintf(a.env.Stderr, "soto: %v\n", p.Err)
				}
			}

			return nil
		}),
	}
}

func describeProject(p config.Project) (form, source, state string) {
	switch {
	case p.Err != nil:
		return "-", "-", "invalid"
	case p.IsGroup():
		return "group", strings.Join(p.Members, ","), "ok"
	}

	if _, err := os.Stat(p.Path); err != nil {
		return "repository", p.Path, "missing"
	}

	return "repository", p.Path, "ok"
}

func (a *app) projectSetupCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "setup [-p <project>]",
		Short: "Edit the setup script of a repository project",
		Long: "Opens the setup script of a repository project in the editor named by\n" +
			"$VISUAL or $EDITOR. If the script does not exist, soto first creates it\n" +
			"from a template and makes it executable.",
		Args:                  cobra.NoArgs,
		DisableFlagsInUseLine: true,
		RunE: a.run(func(cmd *cobra.Command, _ []string) error {
			_, projects, err := a.load()
			if err != nil {
				return err
			}

			p, err := a.selectProject(cmd, projects)
			if err != nil {
				return err
			}

			if p.IsGroup() {
				return fmt.Errorf("project %q is a group project, and only a repository project has a setup script", p.ID)
			}

			script := p.SetupScript()

			if _, err := os.Stat(script); errors.Is(err, fs.ErrNotExist) {
				if err := os.WriteFile(script, setupTemplate, 0o755); err != nil {
					return err
				}
			}

			return a.edit(cmd, script)
		}),
	}

	addProjectFlag(a, cmd)

	return cmd
}

func (a *app) edit(cmd *cobra.Command, file string) error {
	editor := a.env.Getenv("VISUAL")
	if editor == "" {
		editor = a.env.Getenv("EDITOR")
	}

	if editor == "" {
		return fmt.Errorf("set $VISUAL or $EDITOR to edit %s", file)
	}

	// The shell splits the editor setting, which can contain options such as
	// "code --wait".
	run := exec.CommandContext(cmd.Context(), "sh", "-c", editor+` "$1"`, "sh", file)
	run.Stdin = a.env.Stdin
	run.Stdout = a.env.Stdout
	run.Stderr = a.env.Stderr

	if err := run.Run(); err != nil {
		return fmt.Errorf("editor %q: %w", editor, err)
	}

	return nil
}

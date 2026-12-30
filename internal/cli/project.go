package cli

import (
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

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
		RunE:  helpOrUnknown,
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
		Args:                  checkArgs(cobra.MaximumNArgs(1)),
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(a.env.Getenv, a.env.Home)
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

				p, err := cfg.AddGroup(id, members)
				if err != nil {
					return err
				}

				logf(a.env.Stderr, "registered project %q with members %s", p.ID, strings.Join(members, ", "))

				return nil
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

			logf(a.env.Stderr, "registered project %q at %s", p.ID, cfg.Tilde(source))

			return nil
		},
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

func (a *app) projectListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the registered projects",
		Args:  checkArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, projects, err := a.load()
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

			for _, p := range projects.Invalid {
				logf(a.env.Stderr, "soto: %v", p.Err)
			}

			return nil
		},
	}
}

// projectRow returns the row of a valid project in the project list.
func projectRow(p config.Project) []string {
	if p.Group {
		ids := make([]string, 0, len(p.Repos))
		for _, repo := range p.Repos {
			ids = append(ids, repo.ID)
		}

		return []string{p.ID, "group", strings.Join(ids, ","), "ok"}
	}

	path, state := p.Repos[0].Path, "ok"
	if _, err := os.Stat(path); err != nil {
		state = "missing"
	}

	return []string{p.ID, "repository", path, state}
}

func (a *app) projectSetupCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "setup [-p <project>]",
		Short: "Edit the setup script of a repository project",
		Long: "Opens the setup script of a repository project in the editor named by\n" +
			"$VISUAL or $EDITOR. If the script does not exist, soto first creates it\n" +
			"from a template and makes it executable.",
		Args:                  checkArgs(cobra.NoArgs),
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, projects, err := a.load()
			if err != nil {
				return err
			}

			p, err := a.selectProject(cmd, projects)
			if err != nil {
				return err
			}

			if p.Group {
				return fmt.Errorf("project %q is a group project, and only a repository project has a setup script", p.ID)
			}

			script := p.Repos[0].SetupScript()

			if _, err := os.Stat(script); errors.Is(err, fs.ErrNotExist) {
				if err := os.WriteFile(script, setupTemplate, 0o755); err != nil {
					return err
				}
			}

			return a.edit(cmd, script)
		},
	}

	a.addProjectFlag(cmd)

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

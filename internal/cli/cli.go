// Package cli is the command line of soto.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/workspace"
)

// version is set at build time with -ldflags "-X ...cli.version=1.2.3".
var version = ""

// ErrPickAborted is the error of a picker that the user left without a
// selection.
var ErrPickAborted = errors.New("no selection")

// Env is everything that a run of soto takes from its surroundings.
type Env struct {
	Args   []string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
	// Environ is the environment in the form of os.Environ. soto passes it to
	// setup scripts and to the commands of soto exec.
	Environ []string
	// Dir is the current directory.
	Dir  string
	Home string
	// Pick shows the labels in an interactive list and returns the index of
	// the selected one, or ErrPickAborted. It is nil when soto does not run in
	// a terminal.
	Pick func(ctx context.Context, labels []string) (int, error)
}

// usageError marks an invalid command line, which ends soto with exit code 2.
type usageError struct{ error }

func usageErrorf(format string, args ...any) error {
	return usageError{fmt.Errorf(format, args...)}
}

type app struct {
	env Env
}

// Main runs soto with the surroundings of the process and returns the exit
// code.
func Main(ctx context.Context) int {
	home, err := os.UserHomeDir()
	if err != nil {
		logf(os.Stderr, "soto: %v", err)

		return 1
	}

	dir, err := os.Getwd()
	if err != nil {
		logf(os.Stderr, "soto: %v", err)

		return 1
	}

	env := Env{
		Args:    os.Args[1:],
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Getenv:  os.Getenv,
		Environ: os.Environ(),
		Dir:     dir,
		Home:    home,
		Pick:    terminalPicker(os.Stdin),
	}

	return Run(ctx, env)
}

// Run runs one soto command and returns the exit code.
func Run(ctx context.Context, env Env) int {
	a := &app{env: env}

	root := a.rootCommand()
	root.SetArgs(env.Args)
	root.SetIn(env.Stdin)
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)

	err := root.ExecuteContext(ctx)
	_, isUsage := errors.AsType[usageError](err)

	switch {
	case err == nil:
		return 0
	case errors.Is(err, errReported) || errors.Is(err, ErrPickAborted):
		return 1
	case isUsage:
		logf(env.Stderr, "soto: %v\nRun 'soto --help' for usage.", err)

		return 2
	}

	for _, failure := range failures(err) {
		logf(env.Stderr, "soto: %v%s", failure, hint(failure))
	}

	return 1
}

func (a *app) rootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "soto",
		Short:         "Manage Git worktrees as workspaces",
		Long:          "soto manages Git worktrees as workspaces. A workspace holds one branch of one\nrepository, or the same branch of several repositories in one directory.",
		Version:       buildVersion(),
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs,
		RunE:          helpOrUnknown,
	}

	root.CompletionOptions.DisableDefaultCmd = true
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	root.SetVersionTemplate("soto {{.Version}}\n")

	root.AddCommand(
		a.createCommand(),
		a.switchCommand(),
		a.removeCommand(),
		a.listCommand(),
		a.execCommand(),
		a.projectCommand(),
		a.shellCommand(),
	)

	return root
}

func buildVersion() string {
	if version != "" {
		return version
	}

	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}

	return "(devel)"
}

// checkArgs returns the check of the positional arguments of a command. An error
// is a usage error.
func checkArgs(check cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := check(cmd, args); err != nil {
			return usageError{err}
		}

		// cobra checks the options that exclude each other only after this
		// function, and its error then looks like an error of the command.
		if err := cmd.ValidateFlagGroups(); err != nil {
			return usageError{err}
		}

		return nil
	}
}

// helpOrUnknown is the function of a command that only groups other commands.
func helpOrUnknown(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return usageErrorf("unknown command %q for %q", args[0], cmd.CommandPath())
	}

	return cmd.Help()
}

func (a *app) addProjectFlag(cmd *cobra.Command) {
	cmd.Flags().StringP("project", "p", "", "id of the project to act on")
	_ = cmd.RegisterFlagCompletionFunc("project", a.completeProjects)
}

func (a *app) load() (*config.Config, config.Projects, error) {
	cfg, err := config.Load(a.env.Getenv, a.env.Home)
	if err != nil {
		return nil, config.Projects{}, err
	}

	projects, err := cfg.LoadProjects()

	return cfg, projects, err
}

// selectProject picks the project from the -p option or from the current
// directory.
func (a *app) selectProject(cmd *cobra.Command, projects config.Projects) (config.Project, error) {
	id, _ := cmd.Flags().GetString("project")

	p, err := workspace.Select(cmd.Context(), projects, id, a.env.Dir)
	if errors.Is(err, workspace.ErrNoProject) {
		return p, errors.New("the current directory is not inside a workspace or a registered repository; pass -p <project>")
	}

	return p, err
}

// selectOrRegister picks the project like selectProject, and registers the
// repository of the current directory when no project has it.
func (a *app) selectOrRegister(cmd *cobra.Command, cfg *config.Config, projects config.Projects) (config.Project, error) {
	ctx := cmd.Context()
	id, _ := cmd.Flags().GetString("project")

	p, err := workspace.Select(ctx, projects, id, a.env.Dir)
	if !errors.Is(err, workspace.ErrNoProject) {
		return p, err
	}

	source, err := workspace.SourceRepository(ctx, cfg, a.env.Dir)
	if errors.Is(err, workspace.ErrNotRepository) {
		return p, fmt.Errorf("the current directory is not inside a workspace or a Git repository; pass -p <project>\n%w", err)
	}
	if err != nil {
		return p, err
	}

	p, err = cfg.AddRepository(filepath.Base(source), source)
	if errors.Is(err, config.ErrExists) {
		if other, ok := registeredMeanwhile(cfg, filepath.Base(source), source); ok {
			return other, nil
		}
	}
	if errors.Is(err, config.ErrExists) || errors.Is(err, config.ErrInvalidID) {
		return p, fmt.Errorf("cannot register %s: %w\nregister it under another id with: soto project add --id <id> %s", cfg.Tilde(source), err, source)
	}
	if err != nil {
		return p, err
	}

	logf(a.env.Stderr, "registered project %q at %s", p.ID, cfg.Tilde(source))

	return p, nil
}

// registeredMeanwhile returns the project of the repository at source when
// another soto process registered it after this process loaded the projects.
func registeredMeanwhile(cfg *config.Config, id, source string) (config.Project, bool) {
	projects, err := cfg.LoadProjects()
	if err != nil {
		return config.Project{}, false
	}

	p, err := projects.Get(id)

	return p, err == nil && !p.Group && p.Repos[0].Path == source
}

// arrive reports the directory that the shell changes to: on standard output
// for other programs, and in the file that the shell function reads.
func (a *app) arrive(dir string) error {
	if _, err := fmt.Fprintln(a.env.Stdout, dir); err != nil {
		return err
	}

	file := a.env.Getenv("SOTO_CD_FILE")
	if file == "" {
		return nil
	}

	return os.WriteFile(file, []byte(dir+"\n"), 0o600)
}

// logf writes one message to standard error. It ignores the write error,
// because a failed write to standard error leaves no place to report it.
func logf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format+"\n", args...)
}

// writeTable prints rows as aligned columns. The first row is the header.
func writeTable(w io.Writer, rows [][]string) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)

	for _, row := range rows {
		if _, err := fmt.Fprintln(table, strings.Join(row, "\t")); err != nil {
			return err
		}
	}

	return table.Flush()
}

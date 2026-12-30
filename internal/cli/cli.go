// Package cli is the command line of soto.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"slices"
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
	// Environ is the environment in the form of os.Environ. soto reads its own
	// variables from it and passes it to every program that it starts. Only the
	// programs themselves are found through the PATH of the process.
	Environ []string
	// Dir is the current directory.
	Dir  string
	Home string
	// Pick shows the labels in an interactive list and returns the index of
	// the selected one, or ErrPickAborted. It is nil when soto does not run in
	// a terminal.
	Pick func(ctx context.Context, labels []string) (int, error)
}

func (e Env) getenv(name string) string {
	for _, entry := range slices.Backward(e.Environ) {
		if value, ok := strings.CutPrefix(entry, name+"="); ok {
			return value
		}
	}

	return ""
}

// programEnviron returns the environment without SOTO_CD_FILE, which belongs to
// the shell function. A program that wrote to that file would change the
// directory of the shell.
func (e Env) programEnviron() []string {
	return slices.DeleteFunc(slices.Clone(e.Environ), func(entry string) bool {
		return strings.HasPrefix(entry, "SOTO_CD_FILE=")
	})
}

// usageError marks an invalid command line, which ends soto with exit code 2.
type usageError struct{ error }

func usageErrorf(format string, args ...any) error {
	return usageError{fmt.Errorf(format, args...)}
}

// reportedError marks the error of a command whose report already named every
// failure.
type reportedError struct{ error }

// app holds what the commands share. A method with the suffix Command defines
// the command line of a command: it stores the options in a struct and passes
// them to the method that does the work.
type app struct {
	env        Env
	workspaces workspace.Manager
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
		Environ: os.Environ(),
		Dir:     dir,
		Home:    home,
		Pick:    terminalPicker(os.Stdin),
	}

	return Run(ctx, env)
}

// Run runs one soto command and returns the exit code.
func Run(ctx context.Context, env Env) int {
	a := &app{
		env:        env,
		workspaces: workspace.Manager{Home: env.Home, Environ: env.programEnviron()},
	}

	root := a.rootCommand()
	root.SetArgs(env.Args)
	root.SetIn(env.Stdin)
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)

	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}

	if _, reported := errors.AsType[reportedError](err); reported || errors.Is(err, ErrPickAborted) {
		return 1
	}

	if _, isUsage := errors.AsType[usageError](err); isUsage {
		logf(env.Stderr, "soto: %v\nRun 'soto --help' for usage.", err)

		return 2
	}

	printError(env.Stderr, err)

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

// projectFlag adds the option -p, which stores its value in id.
func (a *app) projectFlag(cmd *cobra.Command, id *string) {
	cmd.Flags().StringVarP(id, "project", "p", "", "id of the project to act on")
	_ = cmd.RegisterFlagCompletionFunc("project", a.completeProjects)
}

func (a *app) store() (*config.Store, error) {
	return config.Open(a.env.getenv, a.env.Home)
}

func (a *app) projects() (config.Projects, error) {
	store, err := a.store()
	if err != nil {
		return config.Projects{}, err
	}

	return store.Projects()
}

// project returns the project of the option -p, or the one of the current
// directory when id is empty.
func (a *app) project(ctx context.Context, id string) (config.Project, error) {
	projects, err := a.projects()
	if err != nil {
		return config.Project{}, err
	}

	p, err := a.workspaces.SelectProject(ctx, projects, id, a.env.Dir)
	if errors.Is(err, workspace.ErrNoProject) {
		return config.Project{}, errors.New("the current directory is not inside a workspace or a registered repository; pass -p <project>")
	}

	return p, err
}

// projectOrAll returns the project of the option -p, or every valid project
// when id is empty.
func (a *app) projectOrAll(id string) ([]config.Project, error) {
	projects, err := a.projects()
	if err != nil {
		return nil, err
	}

	if id == "" {
		return projects.Valid, nil
	}

	p, err := projects.Get(id)
	if err != nil {
		return nil, err
	}

	return []config.Project{p}, nil
}

// runner starts programs that write their standard output to stdout and get no
// input.
func (a *app) runner(stdout io.Writer) workspace.Runner {
	return workspace.Runner{Environ: a.env.programEnviron(), Stdout: stdout, Stderr: a.env.Stderr}
}

// arrive reports the directory that the shell changes to: on standard output
// for other programs, and in the file that the shell function reads.
func (a *app) arrive(dir string) error {
	if _, err := fmt.Fprintln(a.env.Stdout, dir); err != nil {
		return err
	}

	file := a.env.getenv("SOTO_CD_FILE")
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

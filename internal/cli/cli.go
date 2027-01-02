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

	"github.com/spf13/cobra"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/picker"
	"github.com/jcyamacho/soto/internal/workspace"
)

// version is set at build time with -ldflags "-X ...cli.version=1.2.3".
var version = ""

// Env is everything that a run of soto takes from its surroundings.
type Env struct {
	Args   []string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// StdoutIsTerminal and StderrIsTerminal report whether a person reads the
	// stream on a terminal.
	StdoutIsTerminal bool
	StderrIsTerminal bool
	// Environ is the environment in the form of os.Environ. soto reads its own
	// variables from it and passes the rest to every program that it starts. Only
	// the programs themselves are found through the PATH of the process.
	Environ []string
	// Dir is the current directory.
	Dir  string
	Home string
	// Pick is nil when soto does not run in a terminal.
	Pick PickFunc
}

// PickFunc lets the user choose one of the items and returns its index, or
// picker.ErrAborted. picker.Run describes how it uses describe.
type PickFunc func(ctx context.Context, items []picker.Item, describe picker.DescribeFunc) (int, error)

// showsEscapes reports whether the terminal of the user supports ANSI escape
// sequences.
func (e Env) showsEscapes() bool {
	terminal := e.getenv("TERM")

	return terminal != "" && terminal != "dumb"
}

// wantsColor reports whether the user wants color on the terminal.
func (e Env) wantsColor() bool {
	return e.showsEscapes() && e.getenv("NO_COLOR") == ""
}

func (e Env) getenv(name string) string {
	for _, entry := range slices.Backward(e.Environ) {
		if value, ok := strings.CutPrefix(entry, name+"="); ok {
			return value
		}
	}

	return ""
}

// programEnviron returns the environment without the variables that belong only
// to the caller of soto.
func (e Env) programEnviron() []string {
	return slices.DeleteFunc(slices.Clone(e.Environ), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")

		return belongsToCaller(name)
	})
}

func belongsToCaller(name string) bool {
	switch name {
	// A program that wrote to this file would change the directory of the shell.
	case "SOTO_CD_FILE":
		return true
	// Git sets these variables for a hook or an alias. They select a repository
	// whatever the working directory is, and soto works in other repositories.
	case "GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
		"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_GRAFT_FILE", "GIT_SHALLOW_FILE",
		"GIT_PREFIX":
		return true
	}

	return false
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
	env    Env
	stdout output
	stderr output
	// progress is true when soto can show a temporary line on standard error.
	progress   bool
	workspaces workspace.Manager
}

// Run runs one soto command and returns the exit code.
func Run(ctx context.Context, env Env) int {
	color := env.wantsColor()

	a := &app{
		env:        env,
		stdout:     output{w: env.Stdout, color: color && env.StdoutIsTerminal},
		stderr:     output{w: env.Stderr, color: color && env.StderrIsTerminal},
		progress:   env.showsEscapes() && env.StderrIsTerminal,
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

	if _, reported := errors.AsType[reportedError](err); reported || errors.Is(err, picker.ErrAborted) {
		return 1
	}

	if _, isUsage := errors.AsType[usageError](err); isUsage {
		a.stderr.errorf("%v\nRun 'soto --help' for usage.", err)

		return 2
	}

	printError(a.stderr, err)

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
		a.configCommand(),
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

	return a.workspaces.SelectProject(ctx, projects, id, a.env.Dir)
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
// for other programs, and to the shell function.
func (a *app) arrive(dir string) error {
	if _, err := fmt.Fprintln(a.env.Stdout, dir); err != nil {
		return err
	}

	return a.changeDir(dir)
}

// hasShellIntegration reports whether the shell function started soto.
func (a *app) hasShellIntegration() bool {
	return a.env.getenv("SOTO_CD_FILE") != ""
}

// changeDir writes dir to the file that the shell function reads. It does
// nothing without shell integration.
func (a *app) changeDir(dir string) error {
	if !a.hasShellIntegration() {
		return nil
	}

	return os.WriteFile(a.env.getenv("SOTO_CD_FILE"), []byte(dir+"\n"), 0o600)
}

package cli

import (
	"context"
	"os"

	"golang.org/x/term"
)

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
		Args:             os.Args[1:],
		Stdin:            os.Stdin,
		Stdout:           os.Stdout,
		Stderr:           os.Stderr,
		StdoutIsTerminal: term.IsTerminal(int(os.Stdout.Fd())),
		StderrIsTerminal: term.IsTerminal(int(os.Stderr.Fd())),
		Environ:          os.Environ(),
		Dir:              dir,
		Home:             home,
		Pick:             terminalPicker(os.Stdin, os.Environ()),
	}

	return Run(ctx, env)
}

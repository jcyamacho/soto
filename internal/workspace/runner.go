package workspace

import (
	"context"
	"io"
	"os/exec"
	"slices"
	"syscall"
	"time"
)

// stopDelay is how long a program gets to end after soto asks it to stop.
const stopDelay = 5 * time.Second

// Runner starts the programs of the user: setup and teardown scripts, the
// command of `soto exec`, and the editor.
type Runner struct {
	// Environ is their environment, in the form of os.Environ.
	Environ []string
	// Stdin is nil for a program that gets no input.
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Run runs a program in dir, with variables added to the environment. The
// program receives SIGTERM when ctx is canceled, and is killed only when it
// still runs after stopDelay. A program that is killed at once cannot clean up,
// and can leave a lock file behind.
func (r Runner) Run(ctx context.Context, dir string, variables []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	// With an explicit environment, os/exec does not set PWD to the working
	// directory of the program.
	cmd.Env = slices.Concat(r.Environ, []string{"PWD=" + dir}, variables)
	cmd.Stdin = r.Stdin
	cmd.Stdout = r.Stdout
	cmd.Stderr = r.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = stopDelay

	return cmd.Run()
}

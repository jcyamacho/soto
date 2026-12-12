// Command soto manages Git worktrees as workspaces.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/jcyamacho/soto/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Main(ctx)
	stop()

	os.Exit(code)
}

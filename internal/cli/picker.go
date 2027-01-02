package cli

import (
	"context"
	"os"

	"golang.org/x/term"

	"github.com/jcyamacho/soto/internal/picker"
)

// terminalPicker returns the picker of `soto switch`, or nil when stdin is not
// a terminal. The picker draws on the terminal device, so standard output
// stays free for the destination path.
func terminalPicker(stdin *os.File, environ []string) PickFunc {
	if !term.IsTerminal(int(stdin.Fd())) {
		return nil
	}

	return func(ctx context.Context, items []picker.Item, describe picker.DescribeFunc) (int, error) {
		terminal, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
		if err != nil {
			return 0, err
		}
		defer func() { _ = terminal.Close() }()

		return picker.Run(ctx, stdin, terminal, environ, items, describe)
	}
}

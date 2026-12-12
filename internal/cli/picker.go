package cli

import (
	"context"
	"errors"
	"os"

	"github.com/ktr0731/go-fuzzyfinder"
	"golang.org/x/term"
)

// terminalPicker returns the picker of `soto switch`, or nil when stdin is not
// a terminal. The picker draws on the terminal device, so standard output
// stays free for the destination path.
func terminalPicker(stdin *os.File) func(ctx context.Context, labels []string) (int, error) {
	if !term.IsTerminal(int(stdin.Fd())) {
		return nil
	}

	return func(ctx context.Context, labels []string) (int, error) {
		index, err := fuzzyfinder.Find(
			labels,
			func(i int) string { return labels[i] },
			fuzzyfinder.WithContext(ctx),
		)
		if errors.Is(err, fuzzyfinder.ErrAbort) {
			return 0, ErrPickAborted
		}

		return index, err
	}
}

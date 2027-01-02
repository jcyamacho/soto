// Package picker lets the user choose one entry of a list on the terminal, next
// to a panel that describes the current entry.
package picker

import (
	"context"
	"errors"
	"io"
	"runtime"
	"sync"

	tea "charm.land/bubbletea/v2"
)

// ErrAborted is the error of a picker that the user left without a selection.
var ErrAborted = errors.New("no selection")

// Item is one entry of the list.
type Item struct {
	// Section is the heading above the entry. The entries of a section are next to
	// each other.
	Section string
	Project string
	// Branch is empty when only the detail knows it.
	Branch string
}

// Detail describes an entry. Its texts can contain ANSI styles.
type Detail struct {
	// Branch fills the row of an item without a branch. It has no style.
	Branch string
	// State is the word at the end of the row. It can be empty.
	State string
	// Text has the lines of the panel.
	Text string
}

// DescribeFunc returns the detail of the item with the given index. The picker
// calls it for several items at the same time, and cancels ctx when it closes.
type DescribeFunc func(ctx context.Context, index int) Detail

// Run shows the items until the user chooses one, and returns its index. It
// returns ErrAborted when the user leaves. There must be at least one item.
// environ is the environment of the terminal, in the form of os.Environ.
func Run(ctx context.Context, in io.Reader, out io.Writer, environ []string, items []Item, describe DescribeFunc) (int, error) {
	describing, cancel := context.WithCancel(ctx)
	defer cancel()

	program := tea.NewProgram(
		newModel(items),
		tea.WithContext(ctx),
		tea.WithInput(in),
		tea.WithOutput(out),
		tea.WithEnvironment(environ),
		// The caller already cancels ctx when soto receives a signal.
		tea.WithoutSignalHandler(),
	)

	var wg sync.WaitGroup
	wg.Go(func() {
		describeAll(describing, len(items), describe, func(msg detailMsg) { program.Send(msg) })
	})

	final, err := program.Run()

	cancel()
	wg.Wait()

	if ctx.Err() != nil {
		return 0, ctx.Err()
	}

	if err != nil {
		return 0, err
	}

	if m, ok := final.(model); ok {
		if index, chosen := m.choice(); chosen {
			return index, nil
		}
	}

	return 0, ErrAborted
}

// describeAll describes the items in the order of the list, as many at the same
// time as there are processors. It returns when no description is running.
func describeAll(ctx context.Context, count int, describe DescribeFunc, send func(detailMsg)) {
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	defer wg.Wait()

	for index := range count {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}

		wg.Go(func() {
			send(detailMsg{index: index, detail: describe(ctx, index)})
			<-slots
		})
	}
}

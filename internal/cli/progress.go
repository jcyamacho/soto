package cli

import (
	"io"
	"strings"
	"sync"
	"time"

	"github.com/jcyamacho/soto/internal/config"
)

const (
	// progressDelay keeps the progress line away from a command that is fast.
	progressDelay = 300 * time.Millisecond
	progressTick  = 100 * time.Millisecond

	progressFrames = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"

	// A line that the terminal wrapped could not be erased.
	wrapOff   = "\x1b[?7l"
	wrapOn    = "\x1b[?7h"
	eraseLine = "\r\x1b[K"

	hideCursor    = "\x1b[?25l"
	showCursor    = "\x1b[?25h"
	saveCursor    = "\x1b7"
	restoreCursor = "\x1b8"
)

// showChecking shows that soto checks the repositories of p, until the caller
// calls done.
func (a *app) showChecking(p config.Project) (done func()) {
	ids := make([]string, 0, len(p.Repos))
	for _, repo := range p.Repos {
		ids = append(ids, repo.ID)
	}

	return a.showProgress("Checking " + strings.Join(ids, ", "))
}

// showProgress shows text as a temporary line, until the caller calls done.
// Nothing else in soto can write to standard error before that. It shows
// nothing when standard error does not support the line.
func (a *app) showProgress(text string) (done func()) {
	if !a.progress {
		return func() {}
	}

	return startProgress(a.stderr, text)
}

// startProgress shows a temporary line with text on a terminal. The function
// done erases the line, and returns when it is gone.
func startProgress(terminal output, text string) (done func()) {
	stop := make(chan struct{})
	var wg sync.WaitGroup

	wg.Go(func() { animate(terminal, text, stop) })

	return func() {
		close(stop)
		wg.Wait()
	}
}

func animate(terminal output, text string, stop <-chan struct{}) {
	select {
	case <-stop:
		return
	case <-time.After(progressDelay):
	}

	// A failed write leaves nothing to show, and is no reason to stop a command.
	show := func(s string) { _, _ = io.WriteString(terminal.w, s) }

	show(hideCursor + wrapOff + "  " + text + " " + wrapOn)
	defer show(eraseLine + showCursor)

	ticker := time.NewTicker(progressTick)
	defer ticker.Stop()

	frames := []rune(progressFrames)

	for i := 0; ; i++ {
		// Git and SSH can ask for a password on this line, and soto does not
		// know when. Each frame therefore changes only the first cell of the
		// line, and returns the cursor to where the prompt or the user left it.
		frame := span{string(frames[i%len(frames)]), cyan}
		show(saveCursor + "\r" + terminal.render(frame) + restoreCursor)

		select {
		case <-stop:
			return
		case <-ticker.C:
		}
	}
}

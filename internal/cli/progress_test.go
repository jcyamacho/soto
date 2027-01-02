package cli

import (
	"bytes"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestProgressIsSilentForAFastCommand(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var terminal bytes.Buffer

		done := startProgress(output{w: &terminal}, "Checking api")
		time.Sleep(progressDelay / 2)
		done()

		if terminal.Len() > 0 {
			t.Errorf("got %q, want no output", terminal.String())
		}
	})
}

// A prompt of Git or SSH can share the line, so the animation must not change
// more than the first cell or move the cursor.
func TestProgressAnimatesOnlyTheFirstCell(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var terminal bytes.Buffer

		done := startProgress(output{w: &terminal}, "Checking api")
		time.Sleep(progressDelay + 3*progressTick/2)
		done()

		frames, erased := strings.CutSuffix(terminal.String(), eraseLine+showCursor)
		if !erased {
			t.Errorf("the line stays: %q", terminal.String())
		}

		_, frames, shown := strings.Cut(frames, "  Checking api "+wrapOn)
		if !shown {
			t.Errorf("no text in %q", terminal.String())
		}

		if want := "\x1b7\r⠋\x1b8\x1b7\r⠙\x1b8"; frames != want {
			t.Errorf("got frames %q, want %q", frames, want)
		}
	})
}

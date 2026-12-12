package workspace

import (
	"fmt"
	"io"
	"strings"

	"github.com/jcyamacho/soto/internal/config"
)

// report writes the lines that a command reports on standard error: one line
// for each repository, and warnings and errors that concern the workspace.
type report struct {
	w       io.Writer
	idWidth int
}

func newReport(w io.Writer, repos []config.Project) report {
	width := 0
	for _, repo := range repos {
		width = max(width, len(repo.ID))
	}

	return report{w: w, idWidth: width}
}

func (r report) line(id, status, detail string) {
	line := fmt.Sprintf("%-*s  %-7s  %s", r.idWidth, id, status, detail)

	r.notef("%s", strings.TrimRight(line, " "))
}

// notef writes one line. It ignores the write error, because a failed write to
// standard error leaves no place to report it.
func (r report) notef(format string, args ...any) {
	_, _ = fmt.Fprintf(r.w, format+"\n", args...)
}

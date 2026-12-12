package workspace

import (
	"fmt"
	"io"
	"strings"

	"github.com/jcyamacho/soto/internal/config"
)

// report writes one line for each repository of a command.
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

	fmt.Fprintln(r.w, strings.TrimRight(line, " "))
}

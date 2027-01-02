package cli

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// style is how a terminal shows a text, as the parameter of an ANSI escape
// sequence. The colors are the basic ones, which the theme of the terminal
// defines.
type style string

const (
	plain   style = ""
	bold    style = "1"
	faint   style = "2"
	red     style = "31"
	green   style = "32"
	yellow  style = "33"
	magenta style = "35"
	cyan    style = "36"
)

// span is a text with one style.
type span struct {
	text  string
	style style
}

// output is a standard stream of soto. The styles add only escape sequences to
// the text, so both forms of an output say the same.
type output struct {
	w io.Writer
	// color is false when a program reads the stream or the user wants no color.
	color bool
}

func (o output) render(s span) string {
	if !o.color || s.style == plain || s.text == "" {
		return s.text
	}

	return "\x1b[" + string(s.style) + "m" + s.text + "\x1b[0m"
}

// renderPadded is render for a text that fills a column of the given width.
func (o output) renderPadded(s span, width int) string {
	return o.render(s) + strings.Repeat(" ", max(0, width-utf8.RuneCountInString(s.text)))
}

// errorf writes one error message.
func (o output) errorf(format string, args ...any) {
	logf(o.w, "%s %s", o.render(span{"soto:", red}), fmt.Sprintf(format, args...))
}

// warnf writes one warning.
func (o output) warnf(format string, args ...any) {
	logf(o.w, "%s %s", o.render(span{"warning:", yellow}), fmt.Sprintf(format, args...))
}

// writeTable prints the header and the rows as aligned columns. Every row has
// one cell for each column.
func (o output) writeTable(header []string, rows [][]span) error {
	headerRow := make([]span, 0, len(header))
	for _, title := range header {
		headerRow = append(headerRow, span{title, faint})
	}

	rows = append([][]span{headerRow}, rows...)

	widths := make([]int, len(header))
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], utf8.RuneCountInString(cell.text))
		}
	}

	var table strings.Builder

	for _, row := range rows {
		last := len(row) - 1

		for i, cell := range row[:last] {
			table.WriteString(o.renderPadded(cell, widths[i]))
			table.WriteString("  ")
		}

		table.WriteString(o.render(row[last]))
		table.WriteString("\n")
	}

	_, err := io.WriteString(o.w, table.String())

	return err
}

// logf writes one message to standard error. It ignores the write error,
// because a failed write to standard error leaves no place to report it.
func logf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format+"\n", args...)
}

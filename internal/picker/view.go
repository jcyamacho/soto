package picker

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	marker   = "▸ "
	gap      = "  "
	divider  = " │ "
	ellipsis = "…"

	// stateWidth is the length of the longest state. A fixed width keeps the rows
	// in place while the states arrive.
	stateWidth = len("unreadable")
	// minBranchWidth leaves room for the branches that arrive later.
	minBranchWidth = 12
	// minPanelWidth is the width below which the panel would cut most of its lines.
	minPanelWidth = 30
	// headHeight is the line of the query and the empty line below it.
	headHeight = 2
	// columnsHeight is the line of the column names and the empty line below it.
	columnsHeight = 2
)

// View implements tea.Model.
func (m model) View() tea.View {
	listWidth, panelWidth := m.columns()
	count := ""
	if m.query.Value() != "" {
		count = fmt.Sprintf("%d of %d", len(m.matches), len(m.items))
	}

	query := m.query
	queryWidth := max(1, listWidth-len(count)-len(gap))
	query.SetWidth(max(1, queryWidth-len(query.Prompt)-1))

	lines := []string{fit(query.View(), queryWidth) + gap + faint(count), ""}
	list := m.listLines(listWidth)
	panel := m.panelLines(listWidth, panelWidth)

	// The names of the columns stay in place when the list scrolls.
	list = append([]string{gap + faint(m.columnNames(listWidth)), ""}, list...)

	for row := range m.bodyHeight() {
		line := fit(at(list, row), listWidth)
		if panelWidth > 0 {
			line += faint(divider) + ansi.Truncate(at(panel, row), panelWidth, ellipsis)
		}

		lines = append(lines, line)
	}

	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	view.Cursor = query.Cursor()

	return view
}

func (m model) bodyHeight() int { return max(1, m.height-headHeight) }

// columns returns the width of the list and of the panel. The panel has no width
// when the terminal is too narrow for both.
func (m model) columns() (list, panel int) {
	projectWidth, branchWidth := m.nameWidths()
	natural := len(gap) + projectWidth + len(gap) + branchWidth + len(gap) + stateWidth

	list = min(natural, m.width/2)
	panel = m.width - list - ansi.StringWidth(divider)

	if panel < minPanelWidth {
		return m.width, 0
	}

	return list, panel
}

// nameWidths measures all items, so that the filter does not move the columns.
func (m model) nameWidths() (project, branch int) {
	project, branch = len("PROJECT"), minBranchWidth

	for _, item := range m.items {
		project = max(project, ansi.StringWidth(item.Project))
		branch = max(branch, ansi.StringWidth(item.Branch))
	}

	return project, branch
}

// columnWidths shares a list of the given width between the projects and the
// branches. When both do not fit, the one that needs less than half is not cut.
func (m model) columnWidths(width int) (project, branch int) {
	project, branch = m.nameWidths()
	available := max(0, width-3*len(gap)-stateWidth)

	switch half := available / 2; {
	case project+branch <= available || project <= half:
		return project, available - project
	case branch <= half:
		return available - branch, branch
	default:
		return half, available - half
	}
}

func (m model) columnNames(width int) string {
	projectWidth, branchWidth := m.columnWidths(width)

	return fit("PROJECT", projectWidth) + gap + fit("BRANCH", branchWidth) + gap + "STATE"
}

// listLines returns the visible lines of the list, which include the current
// item.
func (m model) listLines(width int) []string {
	if len(m.matches) == 0 {
		return []string{gap + faint("no matches")}
	}

	var lines []string
	current := 0
	section := ""

	for position, index := range m.matches {
		item := m.items[index]

		if item.Section != section {
			if section != "" {
				lines = append(lines, "")
			}

			section = item.Section
			lines = append(lines, gap+faint(section))
		}

		if position == m.cursor {
			current = len(lines)
		}

		lines = append(lines, m.row(index, position == m.cursor, width))
	}

	height := max(1, m.bodyHeight()-columnsHeight)
	first := max(0, min(current-height/2, len(lines)-height))

	return lines[first:min(first+height, len(lines))]
}

func (m model) row(index int, current bool, width int) string {
	item := m.items[index]
	branch, state := item.Branch, faint(ellipsis)

	if detail, described := m.details[index]; described {
		state = detail.State

		if branch == "" {
			branch = detail.Branch
		}
	}

	projectWidth, branchWidth := m.columnWidths(width)
	project := fitMiddle(item.Project, projectWidth)
	branch = fitMiddle(branch, branchWidth)

	accent := ansi.NewStyle().ForegroundColor(ansi.Cyan)
	if !current {
		return gap + project + gap + accent.Styled(branch) + gap + state
	}

	return accent.Styled(marker) + ansi.NewStyle().Bold().Styled(project) + gap + accent.Bold().Styled(branch) + gap + state
}

// panelLines describes the current item. It starts with the name of the project
// when the list has to cut it.
func (m model) panelLines(listWidth, panelWidth int) []string {
	if len(m.matches) == 0 {
		return nil
	}

	index := m.matches[m.cursor]
	project := m.items[index].Project

	var lines []string
	if width, _ := m.columnWidths(listWidth); ansi.StringWidth(project) > width {
		lines = append(lines, ansi.NewStyle().Bold().Styled(fitMiddle(project, panelWidth)))
	}

	detail, described := m.details[index]
	if !described {
		return append(lines, faint("reading"+ellipsis))
	}

	return append(lines, strings.Split(detail.Text, "\n")...)
}

func at(lines []string, row int) string {
	if row < len(lines) {
		return lines[row]
	}

	return ""
}

// fit cuts or pads text to exactly width cells.
func fit(text string, width int) string {
	text = ansi.Truncate(text, width, ellipsis)

	return text + strings.Repeat(" ", max(0, width-ansi.StringWidth(text)))
}

// fitMiddle is fit for a name. It cuts the middle, because names in one list often
// start with the same words.
func fitMiddle(name string, width int) string {
	length := ansi.StringWidth(name)
	if length <= width {
		return fit(name, width)
	}

	end := max(0, width-1) / 2

	return fit(ansi.Truncate(name, width-end, ellipsis)+ansi.TruncateLeft(name, length-end, ""), width)
}

func faint(text string) string { return ansi.NewStyle().Faint().Styled(text) }

package picker

import (
	"maps"
	"slices"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/sahilm/fuzzy"
)

// detailMsg delivers the detail of an item.
type detailMsg struct {
	index  int
	detail Detail
}

// model is the state of the picker. Update returns a new model and does not
// change the old one.
type model struct {
	items []Item
	// details has the items that are already described, by their index.
	details map[int]Detail
	query   textinput.Model
	// matches has the indexes of the items that match the query, in the order of
	// the list.
	matches []int
	// cursor is the position of the current item in matches.
	cursor int
	// accepted is true after the user chose the current item.
	accepted bool

	width, height int
}

func newModel(items []Item) model {
	query := textinput.New()
	query.Prompt = "> "
	query.SetVirtualCursor(false)
	query.Focus()

	matches, cursor := search(items, "")

	return model{items: items, query: query, matches: matches, cursor: cursor}
}

// Init implements tea.Model.
func (m model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height

		return m, nil
	case detailMsg:
		details := maps.Clone(m.details)
		if details == nil {
			details = map[int]Detail{}
		}

		details[msg.index] = msg.detail
		m.details = details

		return m, nil
	case tea.KeyPressMsg:
		return m.press(msg)
	}

	return m.edit(msg)
}

func (m model) press(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "esc", "ctrl+c", "ctrl+d":
		return m, tea.Quit
	case "enter":
		if len(m.matches) == 0 {
			return m, nil
		}

		m.accepted = true

		return m, tea.Quit
	case "up", "ctrl+p", "ctrl+k":
		return m.move(-1), nil
	case "down", "ctrl+n", "ctrl+j":
		return m.move(1), nil
	case "pgup":
		return m.move(-m.bodyHeight()), nil
	case "pgdown":
		return m.move(m.bodyHeight()), nil
	}

	return m.edit(key)
}

// move moves the cursor by steps and stops at the ends of the list.
func (m model) move(steps int) model {
	m.cursor = max(0, min(m.cursor+steps, len(m.matches)-1))

	return m
}

// edit passes msg to the query and filters the list when the query changed.
func (m model) edit(msg tea.Msg) (tea.Model, tea.Cmd) {
	before := m.query.Value()

	var cmd tea.Cmd
	m.query, cmd = m.query.Update(msg)

	if m.query.Value() != before {
		m.matches, m.cursor = search(m.items, m.query.Value())
	}

	return m, cmd
}

// choice returns the index of the item that the user chose.
func (m model) choice() (index int, chosen bool) {
	if !m.accepted {
		return 0, false
	}

	return m.matches[m.cursor], true
}

// search returns the indexes of the items that match the query, in the order of
// the list, and the position of the best match among them.
func search(items []Item, query string) (matches []int, best int) {
	if query == "" {
		for index := range items {
			matches = append(matches, index)
		}

		return matches, 0
	}

	names := make([]string, 0, len(items))
	for _, item := range items {
		names = append(names, item.name())
	}

	ranked := fuzzy.Find(query, names)
	if len(ranked) == 0 {
		return nil, 0
	}

	for _, match := range ranked {
		matches = append(matches, match.Index)
	}

	slices.Sort(matches)

	return matches, slices.Index(matches, ranked[0].Index)
}

// name is the text that the query is compared with.
func (i Item) name() string {
	if i.Branch == "" {
		return i.Project
	}

	return i.Project + " " + i.Branch
}

package picker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func testItems() []Item {
	return []Item{
		{Section: "Workspaces", Project: "api", Branch: "fix-login"},
		{Section: "Workspaces", Project: "web", Branch: "promo"},
		{Section: "Repositories", Project: "api"},
		{Section: "Repositories", Project: "web"},
	}
}

// update sends the messages to a picker on a terminal of the given size.
func update(t *testing.T, items []Item, width, height int, msgs ...tea.Msg) model {
	t.Helper()

	var current tea.Model = newModel(items)
	for _, msg := range append([]tea.Msg{tea.WindowSizeMsg{Width: width, Height: height}}, msgs...) {
		current, _ = current.Update(msg)
	}

	m, ok := current.(model)
	if !ok {
		t.Fatalf("got a %T", current)
	}

	return m
}

func typed(text string) []tea.Msg {
	var msgs []tea.Msg
	for _, r := range text {
		msgs = append(msgs, tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	return msgs
}

func press(code rune) tea.Msg { return tea.KeyPressMsg{Code: code} }

// screen returns the lines of the picker without styles and trailing spaces.
func screen(m model) []string {
	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}

	return lines
}

func wantScreen(t *testing.T, m model, want ...string) {
	t.Helper()

	got := strings.Join(screen(m), "\n")
	if expected := strings.Join(want, "\n"); got != expected {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, expected)
	}
}

func TestViewShowsTheListNextToThePanel(t *testing.T) {
	m := update(t, testItems(), 74, 11,
		detailMsg{index: 0, detail: Detail{State: "dirty", Text: "on fix-login · 1 change\n~/soto/api/api-fix-login"}},
		detailMsg{index: 1, detail: Detail{Branch: "other", State: "merged", Text: "on promo"}},
		detailMsg{index: 3, detail: Detail{Branch: "main", Text: "on main"}},
	)

	wantScreen(t, m,
		">",
		"",
		"  PROJECT  BRANCH        STATE      │ on fix-login · 1 change",
		"                                    │ ~/soto/api/api-fix-login",
		"  Workspaces                        │",
		"▸ api      fix-login     dirty      │",
		"  web      promo         merged     │",
		"                                    │",
		"  Repositories                      │",
		"  api                    …          │",
		"  web      main                     │",
	)
}

func TestViewShowsTheNumberOfMatches(t *testing.T) {
	m := update(t, testItems(), 74, 6, typed("promo")...)

	wantScreen(t, m,
		"> promo                      1 of 4",
		"",
		"  PROJECT  BRANCH        STATE      │ reading…",
		"                                    │",
		"  Workspaces                        │",
		"▸ web      promo         …          │",
	)

	m = update(t, testItems(), 74, 5, typed("zzz")...)
	wantScreen(t, m,
		"> zzz                        0 of 4",
		"",
		"  PROJECT  BRANCH        STATE      │",
		"                                    │",
		"  no matches                        │",
	)
}

func TestViewHidesThePanelOnNarrowTerminal(t *testing.T) {
	m := update(t, testItems(), 50, 6, detailMsg{index: 0, detail: Detail{State: "clean", Text: "panel"}})

	wantScreen(t, m,
		">",
		"",
		"  PROJECT  BRANCH                       STATE",
		"",
		"  Workspaces",
		"▸ api      fix-login                    clean",
	)
}

func TestViewKeepsLongNamesApart(t *testing.T) {
	items := []Item{
		{Section: "Workspaces", Project: "customer-notifications-service", Branch: "feature/retry-failed-webhooks"},
		{Section: "Workspaces", Project: "customer-notifications-worker", Branch: "demo"},
	}

	wantScreen(t, update(t, items, 90, 7, detailMsg{index: 0, detail: Detail{State: "dirty", Text: "on feature"}}),
		">",
		"",
		"  PROJECT         BRANCH           STATE      │ customer-notifications-service",
		"                                              │ on feature",
		"  Workspaces                                  │",
		"▸ custome…ervice  feature…ebhooks  dirty      │",
		"  custome…worker  demo             …          │",
	)

	// A short branch leaves its space to the project.
	wantScreen(t, update(t, items[1:], 90, 6),
		">",
		"",
		"  PROJECT            BRANCH        STATE      │ customer-notifications-worker",
		"                                              │ reading…",
		"  Workspaces                                  │",
		"▸ customer…s-worker  demo          …          │",
	)
}

func TestViewFitsEveryTerminal(t *testing.T) {
	items := testItems()
	items[0].Branch = strings.Repeat("long-branch-", 10)
	detail := detailMsg{index: 0, detail: Detail{State: "unreadable", Text: strings.Repeat(strings.Repeat("text ", 50)+"\n", 50)}}

	for _, size := range [][2]int{{40, 5}, {66, 10}, {80, 24}, {200, 60}} {
		lines := screen(update(t, items, size[0], size[1], detail))
		if len(lines) != size[1] {
			t.Errorf("%v: got %d lines", size, len(lines))
		}

		for _, line := range lines {
			if width := ansi.StringWidth(line); width > size[0] {
				t.Errorf("%v: the line %q has %d cells", size, line, width)
			}
		}
	}
}

func TestViewKeepsTheCurrentItemVisible(t *testing.T) {
	var items []Item
	for i := range 50 {
		items = append(items, Item{Section: "Workspaces", Project: "api", Branch: fmt.Sprintf("b%02d", i)})
	}

	msgs := []tea.Msg{}
	for i := range 50 {
		shown := strings.Join(screen(update(t, items, 80, 12, msgs...)), "\n")
		if want := fmt.Sprintf("▸ api      b%02d", i); !strings.Contains(shown, want) {
			t.Fatalf("no %q in:\n%s", want, shown)
		}

		msgs = append(msgs, press(tea.KeyDown))
	}
}

func TestChoice(t *testing.T) {
	enter := press(tea.KeyEnter)

	tests := map[string]struct {
		msgs []tea.Msg
		want int
		none bool
	}{
		"first":                    {msgs: []tea.Msg{enter}, want: 0},
		"down":                     {msgs: []tea.Msg{press(tea.KeyDown), press(tea.KeyDown), enter}, want: 2},
		"stops at the end":         {msgs: []tea.Msg{press(tea.KeyPgDown), press(tea.KeyDown), enter}, want: 3},
		"stops at the start":       {msgs: []tea.Msg{press(tea.KeyUp), enter}, want: 0},
		"filter":                   {msgs: append(typed("promo"), enter), want: 1},
		"project and branch":       {msgs: append(typed("api fix"), enter), want: 0},
		"best match":               {msgs: append(typed("web"), enter), want: 3},
		"move among the matches":   {msgs: append(typed("web"), press(tea.KeyUp), enter), want: 1},
		"removed filter":           {msgs: append(typed("w"), press(tea.KeyBackspace), enter), want: 0},
		"no match ignores Enter":   {msgs: append(typed("zzz"), enter), none: true},
		"escape":                   {msgs: []tea.Msg{press(tea.KeyEscape)}, none: true},
		"escape with a selection":  {msgs: []tea.Msg{press(tea.KeyDown), press(tea.KeyEscape)}, none: true},
		"detail keeps the current": {msgs: []tea.Msg{press(tea.KeyDown), detailMsg{index: 3}, enter}, want: 1},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			index, chosen := update(t, testItems(), 80, 24, test.msgs...).choice()
			if chosen == test.none || index != test.want {
				t.Errorf("got %d, %t", index, chosen)
			}
		})
	}
}

// The keys must work while the descriptions are still running, and a running
// description must end when the picker closes.
func TestRunDoesNotWaitForDescriptions(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	describe := func(ctx context.Context, _ int) Detail {
		<-ctx.Done()

		return Detail{}
	}

	index, err := Run(ctx, strings.NewReader("promo\r"), io.Discard, []string{"TERM=xterm-256color"}, testItems(), describe)
	if index != 1 || err != nil {
		t.Errorf("got %d, %v", index, err)
	}

	_, err = Run(ctx, strings.NewReader("\x03"), io.Discard, []string{"TERM=xterm-256color"}, testItems(), describe)
	if !errors.Is(err, ErrAborted) {
		t.Errorf("got %v, want %v", err, ErrAborted)
	}
}

func TestRunEndsWithTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	in, _ := io.Pipe()

	var out bytes.Buffer
	_, err := Run(ctx, in, &out, []string{"TERM=xterm-256color"}, testItems(), func(context.Context, int) Detail {
		cancel()

		return Detail{}
	})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want %v", err, context.Canceled)
	}
}

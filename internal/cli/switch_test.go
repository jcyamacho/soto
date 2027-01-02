package cli_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jcyamacho/soto/internal/picker"
)

func TestSwitchWithBranch(t *testing.T) {
	w := newWorld(t)
	api := w.repo("api")
	w.ok(api, "create", "x")
	cdFile := filepath.Join(t.TempDir(), "cd")
	w.env["SOTO_CD_FILE"] = cdFile

	res := w.ok(w.home, "switch", "-p", "api", "x")
	wantEqual(t, res.stdout, w.workspace("api", "x")+"\n")
	wantEqual(t, readFile(t, cdFile), w.workspace("api", "x")+"\n")

	res = w.fails(1, api, "switch", "missing")
	wantContains(t, res.stderr, "soto create -p api missing")
	wantEqual(t, res.stdout, "")
}

func TestSwitchPicker(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(api, "create", "x")
	w.ok(w.home, "create", "-p", "checkout", "y")

	// Without a terminal there is no picker, and the command line is invalid.
	res := w.fails(2, w.home, "switch")
	wantContains(t, res.stderr, "pass the branch")

	var shown []picker.Item
	choice := 1
	w.pick = func(_ context.Context, items []picker.Item, _ picker.DescribeFunc) (int, error) {
		shown = items

		return choice, nil
	}

	res = w.ok(w.home, "switch")
	wantEqual(t, len(shown), 4)
	wantEqual(t, shown[0], picker.Item{Section: "Workspaces", Project: "api", Branch: "x"})
	wantEqual(t, shown[1], picker.Item{Section: "Workspaces", Project: "checkout", Branch: "y"})
	wantEqual(t, shown[2], picker.Item{Section: "Repositories", Project: "api"})
	wantEqual(t, shown[3], picker.Item{Section: "Repositories", Project: "web"})
	wantEqual(t, res.stdout, w.workspace("checkout", "y")+"\n")

	choice = 0
	res = w.ok(w.home, "switch", "-p", "web")
	wantEqual(t, len(shown), 1)
	wantEqual(t, res.stdout, web+"\n")

	w.pick = func(context.Context, []picker.Item, picker.DescribeFunc) (int, error) { return 0, picker.ErrAborted }
	res = w.fails(1, w.home, "switch")
	wantEqual(t, res.stdout+res.stderr, "")
}

func TestSwitchPickerOffersOtherWorkspacesWhenGitCannotReadRepository(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.ok(api, "create", "x")
	w.ok(web, "create", "y")
	breakRepository(t, api)

	w.pick = func(context.Context, []picker.Item, picker.DescribeFunc) (int, error) { return 0, nil }
	res := w.ok(w.home, "switch")

	wantEqual(t, res.stdout, w.workspace("web", "y")+"\n")
	wantContains(t, res.stderr, `soto: project "api": cannot read the repository `+api)
}

// describe opens the picker of soto switch and returns the detail of every item.
func (w *world) describe() map[picker.Item]picker.Detail {
	w.t.Helper()

	details := map[picker.Item]picker.Detail{}
	w.pick = func(ctx context.Context, items []picker.Item, describe picker.DescribeFunc) (int, error) {
		for i, item := range items {
			item.Section = ""
			details[item] = describe(ctx, i)
		}

		return 0, picker.ErrAborted
	}

	w.fails(1, w.home, "switch")

	return details
}

func wantDetail(t *testing.T, got picker.Detail, state string, lines ...string) {
	t.Helper()

	wantEqual(t, got.State, state)
	wantEqual(t, got.Text, strings.Join(lines, "\n"))
}

func TestSwitchDescribesEntries(t *testing.T) {
	w := newWorld(t)
	w.env["NO_COLOR"] = "1"
	api, web := w.repo("api"), w.repo("web")
	w.group(api, web)
	w.ok(api, "create", "x")
	w.ok(w.home, "create", "-p", "checkout", "y")

	apiFirst := git(t, api, "log", "-1", "--format=%h %s")
	webFirst := git(t, web, "log", "-1", "--format=%h %s")

	commitFile(t, w.workspace("api", "x"), "cart.go")
	apiSecond := git(t, w.workspace("api", "x"), "log", "-1", "--format=%h %s")
	writeFile(t, w.workspace("api", "x", "README.md"), "changed", 0o644)
	writeFile(t, w.workspace("api", "x", "new.go"), "new", 0o644)

	writeFile(t, w.workspace("checkout", "y", "api", "new.go"), "new", 0o644)
	git(t, w.workspace("checkout", "y", "web"), "switch", "--quiet", "--create", "other")

	details := w.describe()
	wantDetail(t, details[picker.Item{Project: "api", Branch: "x"}], "dirty",
		"on x · 2 changes", "~/soto/api/api-x",
		"", " M README.md", "?? new.go",
		"", apiSecond, apiFirst)
	wantDetail(t, details[picker.Item{Project: "checkout", Branch: "y"}], "incomplete",
		"on y", "~/soto/checkout/checkout-y",
		"", "api · 1 change", "", "?? new.go", "", apiFirst,
		"", "web · no changes · on other", "", webFirst)
	wantDetail(t, details[picker.Item{Project: "web"}], "",
		"on main · no changes", "~/code/web",
		"", webFirst)

	writeFile(t, filepath.Join(web, "new.go"), "new", 0o644)

	if err := os.RemoveAll(w.workspace("checkout", "y", "web")); err != nil {
		t.Fatal(err)
	}

	details = w.describe()
	wantEqual(t, details[picker.Item{Project: "web"}].State, "dirty")
	wantContains(t, details[picker.Item{Project: "checkout", Branch: "y"}].Text, "\nweb · no worktree")
}

func TestSwitchLimitsTheChanges(t *testing.T) {
	w := newWorld(t)
	w.env["NO_COLOR"] = "1"
	w.ok(w.repo("api"), "create", "x")

	for name := range strings.SplitSeq("abcdefg", "") {
		writeFile(t, w.workspace("api", "x", name), "new", 0o644)
	}

	detail := w.describe()[picker.Item{Project: "api", Branch: "x"}]
	wantContains(t, detail.Text, "on x · 7 changes\n")
	wantContains(t, detail.Text, "?? e\n   and 2 more\n")
}

func TestSwitchDescribesRepositoryWithoutCommits(t *testing.T) {
	w := newWorld(t)
	w.env["NO_COLOR"] = "1"
	empty := filepath.Join(w.home, "code", "empty")
	git(t, w.home, "init", "--quiet", empty)
	w.ok(empty, "project", "add")

	wantDetail(t, w.describe()[picker.Item{Project: "empty"}], "", "on main · no changes", "~/code/empty")
}

func TestSwitchShowsWhyGitCannotReadWorktree(t *testing.T) {
	w := newWorld(t)
	w.env["NO_COLOR"] = "1"
	w.ok(w.repo("api"), "create", "x")
	breakWorktree(t, w.workspace("api", "x"))

	detail := w.describe()[picker.Item{Project: "api", Branch: "x"}]
	wantEqual(t, detail.State, "unreadable")
	wantContains(t, detail.Text, "\n\ngit status: ")
}

func TestSwitchColorsTheState(t *testing.T) {
	w := newWorld(t)
	w.ok(w.repo("api"), "create", "x")

	wantEqual(t, w.describe()[picker.Item{Project: "api", Branch: "x"}].State, "\x1b[32mclean\x1b[0m")
}

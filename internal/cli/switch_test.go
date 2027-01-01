package cli_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jcyamacho/soto/internal/cli"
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

	var shown []string
	choice := 1
	w.pick = func(_ context.Context, labels []string) (int, error) {
		shown = labels

		return choice, nil
	}

	res = w.ok(w.home, "switch")
	wantEqual(t, len(shown), 4)
	wantContains(t, shown[0], "~/soto/api/api-x")
	wantContains(t, shown[1], "~/soto/checkout/checkout-y")
	wantContains(t, shown[2], "~/code/api")
	wantContains(t, shown[3], "~/code/web")
	wantEqual(t, res.stdout, w.workspace("checkout", "y")+"\n")

	choice = 0
	res = w.ok(w.home, "switch", "-p", "web")
	wantEqual(t, len(shown), 1)
	wantEqual(t, res.stdout, web+"\n")

	w.pick = func(context.Context, []string) (int, error) { return 0, cli.ErrPickAborted }
	res = w.fails(1, w.home, "switch")
	wantEqual(t, res.stdout+res.stderr, "")
}

func TestSwitchPickerOffersOtherWorkspacesWhenGitCannotReadRepository(t *testing.T) {
	w := newWorld(t)
	api, web := w.repo("api"), w.repo("web")
	w.ok(api, "create", "x")
	w.ok(web, "create", "y")
	breakRepository(t, api)

	w.pick = func(context.Context, []string) (int, error) { return 0, nil }
	res := w.ok(w.home, "switch")

	wantEqual(t, res.stdout, w.workspace("web", "y")+"\n")
	wantContains(t, res.stderr, `soto: project "api": cannot read the repository `+api)
}

package workspace

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

const defaultRemote = "origin"

// errAmbiguousRemote reports a repository whose remotes do not show which one
// soto must use.
var errAmbiguousRemote = errors.New("cannot choose a remote")

// Remote returns the name of the remote that soto uses for a repository. The
// name is empty when the repository has no such remote.
func Remote(ctx context.Context, repo config.Project) (string, error) {
	remotes, err := git.Repo{Dir: repo.Path}.Remotes(ctx)
	if err != nil {
		return "", err
	}

	name := repo.Remote
	if name == "" {
		name = defaultRemote
	}

	switch {
	case slices.Contains(remotes, name):
		return name, nil
	case repo.Remote != "" || len(remotes) == 0:
		return "", nil
	case len(remotes) == 1:
		return remotes[0], nil
	}

	return "", fmt.Errorf("%w: none of the remotes %s is named %s; set remote in %s",
		errAmbiguousRemote, strings.Join(remotes, ", "), defaultRemote, repo.File())
}

// neverContacted reports whether Git has no branch of the remote locally. That
// is the case for a remote that the user added and has not pushed to or
// fetched from.
func neverContacted(ctx context.Context, r git.Repo, remote string) (bool, error) {
	_, onRemote, err := r.Branches(ctx, remote)

	return len(onRemote) == 0, err
}

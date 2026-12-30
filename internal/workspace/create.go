package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/jcyamacho/soto/internal/config"
	"github.com/jcyamacho/soto/internal/git"
)

// CreateOptions are the options of `soto create`.
type CreateOptions struct {
	Branch string
	// Base is the ref that a new branch starts from. When it is empty, the
	// base comes from the project or from the remote.
	Base    string
	NoFetch bool
}

type action string

const (
	actionExists  action = "exists"
	actionReused  action = "reused"
	actionTracked action = "tracked"
	actionCreated action = "created"
)

type memberPlan struct {
	repo   config.Project
	dir    string
	action action
	// base is the ref that a new branch starts from, as the report shows it.
	base string
	// start is the commit that base resolved to in the check step.
	start string
	// remote is the name of the remote, or empty when there is none.
	remote string
	// warning says that the result can be out of date. It is empty when
	// there is nothing to warn about.
	warning string
}

// CreatePlan is the result of a check step that found no problem.
type CreatePlan struct {
	// Dir is the workspace directory.
	Dir     string
	project config.Project
	branch  string
	members []memberPlan
}

// PlanCreate runs the check step of create for every repository of the
// project. It creates no worktree and no branch. It returns every failed
// check.
func PlanCreate(ctx context.Context, projects config.Projects, p config.Project, opts CreateOptions) (*CreatePlan, []error) {
	if !git.ValidBranchName(ctx, opts.Branch) {
		return nil, []error{fmt.Errorf("%q is not a valid branch name", opts.Branch)}
	}

	repos, err := projects.Repositories(p)
	if err != nil {
		return nil, []error{err}
	}

	plan := &CreatePlan{
		Dir:     Dir(p, opts.Branch),
		project: p,
		branch:  opts.Branch,
		members: make([]memberPlan, len(repos)),
	}

	var errs []error

	if info, err := os.Lstat(plan.Dir); p.IsGroup() && err == nil && !info.IsDir() {
		errs = append(errs, fmt.Errorf("%s exists and is not a directory", plan.Dir))
	}

	// The check of each member contacts its remote, so the members run at the
	// same time.
	memberErrs := make([][]error, len(repos))
	var wg sync.WaitGroup

	for i, repo := range repos {
		wg.Go(func() {
			plan.members[i], memberErrs[i] = checkMember(ctx, repo, memberDir(p, plan.Dir, repo), opts)
		})
	}

	wg.Wait()

	for i, repo := range repos {
		for _, err := range memberErrs[i] {
			errs = append(errs, fmt.Errorf("%s: %w", repo.ID, err))
		}
	}

	if len(errs) > 0 {
		return nil, errs
	}

	return plan, nil
}

func checkMember(ctx context.Context, repo config.Project, dir string, opts CreateOptions) (memberPlan, []error) {
	plan := memberPlan{repo: repo, dir: dir}
	r := git.Repo{Dir: repo.Path}

	worktrees, err := sourceWorktrees(ctx, repo)
	if err != nil {
		return plan, []error{err}
	}

	var errs []error

	remote, err := inspectRemote(ctx, r, repo, opts)
	if err != nil {
		errs = append(errs, err)
	}

	plan.remote = remote.name

	exists, err := checkDestination(worktrees, repo, dir, opts.Branch)
	if err != nil {
		errs = append(errs, err)
	}

	local, err := r.RefExists(ctx, git.LocalRef(opts.Branch))
	if err != nil {
		errs = append(errs, err)
	}

	switch {
	case exists:
		plan.action = actionExists
	case local:
		plan.action = actionReused
	case remote.hasBranch:
		plan.action = actionTracked
	default:
		plan.action = actionCreated

		plan.base, plan.start, err = resolveBase(ctx, r, repo, opts.Base, remote)
		if err != nil {
			errs = append(errs, err)
		}
	}

	if remote.unreachable == nil {
		return plan, errs
	}

	// The failed contact can be the reason for the other failed checks.
	if len(errs) > 0 {
		return plan, append([]error{remote.unreachable}, errs...)
	}

	if plan.action == actionTracked || plan.action == actionCreated {
		plan.warning = remote.warning()
	}

	return plan, nil
}

// sourceWorktrees lists the worktrees of the source repository after it made
// sure that the project path is the main worktree of a repository.
func sourceWorktrees(ctx context.Context, repo config.Project) ([]git.Worktree, error) {
	if _, err := os.Stat(repo.Path); err != nil {
		return nil, fmt.Errorf("path %s does not exist", repo.Path)
	}

	worktrees, err := git.Repo{Dir: repo.Path}.Worktrees(ctx)
	if err != nil {
		return nil, fmt.Errorf("path %s is not a Git repository", repo.Path)
	}

	main := worktrees[0]

	switch {
	case main.Bare:
		return nil, fmt.Errorf("path %s is a bare repository, which soto does not support", repo.Path)
	case !samePath(main.Path, repo.Path):
		return nil, fmt.Errorf("path %s is not the main worktree of its repository, which is %s", repo.Path, main.Path)
	}

	return worktrees, nil
}

// remoteState is what soto knows about the remote of a repository after the
// fetch, or from the local records when soto does not contact the remote.
type remoteState struct {
	// name is empty when the repository has no remote.
	name string
	// empty is true when the remote has no branch as far as soto knows. The
	// repository then works like one without a remote.
	empty bool
	// unreachable is the reason why the remote gave no answer. The state then
	// comes from the local records.
	unreachable   error
	hasBranch     bool
	defaultBranch string
	// baseMissing is true when the remote answered that it does not have the
	// branch of the key base.
	baseMissing bool
}

func (s remoteState) warning() string {
	// Git explains the failure in the first lines, and gives general advice
	// after an empty line.
	reason, _, _ := strings.Cut(s.unreachable.Error(), "\n\n")

	return strings.ReplaceAll(reason, "\n", "; ") + "; soto continues with what Git has locally, which can be out of date"
}

func inspectRemote(ctx context.Context, r git.Repo, repo config.Project, opts CreateOptions) (remoteState, error) {
	name, err := Remote(ctx, repo)
	if err != nil || name == "" {
		return remoteState{}, err
	}

	if opts.NoFetch {
		return recordedState(ctx, r, name, opts.Branch)
	}

	query := []string{opts.Branch}
	if base, _ := remoteBaseBranch(name, repo.Base, opts.Base); base != "" {
		query = append(query, base)
	}

	info, contactErr := r.LsRemote(ctx, name, query...)
	if contactErr != nil {
		state, err := recordedState(ctx, r, name, opts.Branch)
		state.unreachable = fmt.Errorf("cannot reach remote %q: %w", name, contactErr)

		return state, err
	}

	state, err := fetchRemote(ctx, r, name, info, repo, opts)
	if err != nil {
		// The local records still let the other checks run, so that one run
		// reports every failed check.
		state, _ = recordedState(ctx, r, name, opts.Branch)
	}

	return state, err
}

// recordedState returns what Git knows locally about the remote.
func recordedState(ctx context.Context, r git.Repo, name, branch string) (remoteState, error) {
	state := remoteState{name: name}

	var err error

	state.empty, err = neverContacted(ctx, r, name)
	if err != nil {
		return state, err
	}

	state.hasBranch, err = r.RefExists(ctx, git.RemoteRef(name, branch))
	state.defaultBranch, _ = r.RemoteDefaultBranch(ctx, name)

	return state, err
}

// fetchRemote fetches the branches that create needs. info is the answer of
// the remote.
func fetchRemote(ctx context.Context, r git.Repo, name string, info git.RemoteInfo, repo config.Project, opts CreateOptions) (remoteState, error) {
	state := remoteState{
		name:          name,
		hasBranch:     info.Branches[opts.Branch],
		defaultBranch: info.DefaultBranch,
	}

	if info.DefaultBranch == "" {
		hasBranches, err := r.RemoteHasBranches(ctx, name)
		if err != nil {
			return remoteState{}, fmt.Errorf("cannot read the branches of remote %q: %w", name, err)
		}

		if !hasBranches {
			return remoteState{name: name, empty: true}, nil
		}
	}

	base, baseIsDefault := remoteBaseBranch(name, repo.Base, opts.Base)
	state.baseMissing = opts.Base == "" && repo.Base != "" && !info.Branches[repo.Base]

	if baseIsDefault {
		base = info.DefaultBranch
	}

	var fetch []string
	if base != "" && (baseIsDefault || info.Branches[base]) {
		fetch = append(fetch, base)
	}
	if state.hasBranch && opts.Branch != base {
		fetch = append(fetch, opts.Branch)
	}

	if err := r.Fetch(ctx, name, fetch...); err != nil {
		return remoteState{}, fmt.Errorf("cannot fetch from remote %q: %w", name, err)
	}

	recorded, _ := r.RemoteDefaultBranch(ctx, name)

	if state.defaultBranch == "" {
		state.defaultBranch = recorded

		return state, nil
	}

	// remove does not contact the remote, so it needs this record to know the
	// base branch. A project with the key base does not need it.
	if repo.Base == "" && state.defaultBranch != recorded {
		if err := recordDefaultBranch(ctx, r, name, state.defaultBranch); err != nil {
			return remoteState{}, fmt.Errorf("cannot record the default branch of remote %q: %w", name, err)
		}
	}

	return state, nil
}

func recordDefaultBranch(ctx context.Context, r git.Repo, remote, branch string) error {
	// With the option --base, soto does not fetch the default branch, so its
	// remote-tracking ref can be missing.
	exists, err := r.RefExists(ctx, git.RemoteRef(remote, branch))
	if err != nil || !exists {
		return err
	}

	return r.SetRemoteDefaultBranch(ctx, remote, branch)
}

// remoteBaseBranch returns the branch on the remote that the base of a new
// branch names. isDefault is true when the base is the default branch of the
// remote, which only the remote can name. The result is empty when the base
// is a ref that is not a branch on the remote, such as a tag or a commit.
func remoteBaseBranch(remote, configuredBase, baseOption string) (branch string, isDefault bool) {
	if baseOption != "" {
		if branch, ok := strings.CutPrefix(baseOption, remote+"/"); ok {
			return branch, false
		}

		return "", false
	}

	return configuredBase, configuredBase == ""
}

// checkDestination reports whether the worktree of the branch already exists
// at dir. It fails when the branch is checked out elsewhere or when something
// else uses dir.
func checkDestination(worktrees []git.Worktree, repo config.Project, dir, branch string) (bool, error) {
	for _, worktree := range worktrees {
		if worktree.Branch != branch {
			continue
		}

		switch {
		case !samePath(worktree.Path, dir):
			return false, fmt.Errorf("branch %q is checked out in %s", branch, worktree.Path)
		case !isDir(dir):
			return false, fmt.Errorf("the worktree %s is registered in Git but its directory is missing; run: git -C %s worktree prune", dir, repo.Path)
		}

		return true, nil
	}

	for _, worktree := range worktrees {
		if !samePath(worktree.Path, dir) {
			continue
		}

		if worktree.Branch == "" {
			return false, fmt.Errorf("%s is used by a worktree with a detached HEAD", dir)
		}

		return false, fmt.Errorf("%s is used by branch %q", dir, worktree.Branch)
	}

	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(entries) == 0) {
		return false, nil
	}

	return false, fmt.Errorf("%s exists and is not a worktree of %s", dir, repo.Path)
}

// resolveBase returns the name of the base that a new branch starts from, as
// the report shows it, and the commit that the base names.
func resolveBase(ctx context.Context, r git.Repo, repo config.Project, baseOption string, remote remoteState) (name, commit string, err error) {
	hint := fmt.Sprintf("set base in %s or pass --base", repo.File())

	if remote.baseMissing {
		return "", "", fmt.Errorf("the base branch %q does not exist on the remote %q; %s", repo.Base, remote.name, hint)
	}

	name, ref := baseRef(ctx, r, repo, baseOption, remote)
	if ref == "" {
		return "", "", fmt.Errorf("cannot determine the base of the new branch; %s", hint)
	}

	commit, ok, err := r.ResolveCommit(ctx, ref)
	if err != nil {
		return "", "", err
	}

	if !ok {
		return "", "", fmt.Errorf("the base %q does not resolve to a commit; %s", name, hint)
	}

	return name, commit, nil
}

// baseRef returns the name of the base and the ref to resolve. The ref of a
// branch is a full ref name, because Git prefers a tag when a tag and a branch
// have the same short name. Both results are empty when there is no base.
func baseRef(ctx context.Context, r git.Repo, repo config.Project, baseOption string, remote remoteState) (name, ref string) {
	if baseOption != "" {
		return baseOption, baseOption
	}

	branch := repo.Base

	if remote.name == "" || remote.empty {
		if branch == "" {
			branch, _ = r.CurrentBranch(ctx)
		}

		if branch == "" {
			return "", ""
		}

		return branch, git.LocalRef(branch)
	}

	branch = cmp.Or(branch, remote.defaultBranch)
	if branch == "" {
		return "", ""
	}

	return remote.name + "/" + branch, git.RemoteRef(remote.name, branch)
}

// Execute creates the worktrees, links the files of a group project, and runs
// the setup scripts unless skipSetup is set. It writes the report and the
// output of the scripts to stderr. It reports whether every repository and
// every script succeeded. It does not undo what it created: running create
// again completes the workspace.
func (p *CreatePlan) Execute(ctx context.Context, stderr io.Writer, skipSetup bool) bool {
	rep := newReport(stderr, p.repos())
	ok := true

	parent := filepath.Dir(p.Dir)
	if p.project.IsGroup() {
		parent = p.Dir
	}

	for _, member := range p.members {
		if member.warning != "" {
			rep.notef("warning: %s: %s", member.repo.ID, member.warning)
		}
	}

	mkdirErr := os.MkdirAll(parent, 0o755)

	var created []memberPlan

	for _, member := range p.members {
		if member.action == actionExists {
			rep.line(member.repo.ID, string(member.action), p.branch)

			continue
		}

		err := mkdirErr
		if err == nil {
			err = p.addWorktree(ctx, member)
		}

		if err != nil {
			rep.line(member.repo.ID, "failed", err.Error())
			ok = false

			continue
		}

		rep.line(member.repo.ID, string(member.action), p.describe(member))
		created = append(created, member)
	}

	if p.project.IsGroup() && mkdirErr == nil {
		warnings, err := linkFiles(p.project.FilesDir(), p.Dir)
		for _, warning := range warnings {
			rep.notef("warning: %s", warning)
		}

		if err != nil {
			rep.notef("soto: %v", err)
			ok = false
		}
	}

	if skipSetup {
		return ok
	}

	for _, member := range created {
		if err := p.runSetup(ctx, stderr, member); err != nil {
			rep.line(member.repo.ID, "setup-failed", err.Error())
			ok = false
		}
	}

	return ok
}

func (p *CreatePlan) repos() []config.Project {
	repos := make([]config.Project, 0, len(p.members))
	for _, member := range p.members {
		repos = append(repos, member.repo)
	}

	return repos
}

func (p *CreatePlan) addWorktree(ctx context.Context, member memberPlan) error {
	r := git.Repo{Dir: member.repo.Path}

	switch member.action {
	case actionReused:
		return r.AddWorktree(ctx, member.dir, p.branch)
	case actionTracked:
		return r.AddTrackingWorktree(ctx, member.dir, p.branch, member.remote)
	default:
		// The commit from the check step is the start point, so Git cannot
		// read the base as a name that exists only on the remote and check
		// out that remote branch without creating the new one.
		return r.AddNewBranchWorktree(ctx, member.dir, p.branch, member.start)
	}
}

func (p *CreatePlan) describe(member memberPlan) string {
	switch member.action {
	case actionTracked:
		return fmt.Sprintf("%s from %s/%s", p.branch, member.remote, p.branch)
	case actionCreated:
		return fmt.Sprintf("%s from %s", p.branch, member.base)
	default:
		return p.branch
	}
}

func (p *CreatePlan) runSetup(ctx context.Context, stderr io.Writer, member memberPlan) error {
	script := member.repo.SetupScript()

	info, err := os.Stat(script)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	if info.Mode()&0o111 == 0 {
		return fmt.Errorf("%s is not executable", script)
	}

	cmd := stoppable(ctx, script)
	cmd.Dir = member.dir
	cmd.Env = append(os.Environ(),
		"SOTO_PROJECT="+member.repo.ID,
		"SOTO_BRANCH="+p.branch,
		"SOTO_SOURCE="+member.repo.Path,
		"SOTO_WORKTREE="+member.dir,
		"SOTO_WORKSPACE="+p.Dir,
	)
	// Standard output of soto carries only the workspace path.
	cmd.Stdout = stderr
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", script, err)
	}

	return nil
}

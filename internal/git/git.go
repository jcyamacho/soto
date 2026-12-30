// Package git runs the git program for the operations that soto needs.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// ErrNotRepository matches the error of a git command that refused to use its
// directory as a repository. It does not match when git could not run or was
// stopped, because that says nothing about the directory.
var ErrNotRepository = errors.New("not a Git repository")

// Error reports a git command that failed.
type Error struct {
	Args   []string
	Stderr string
	Err    error

	notRepository bool
}

func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = e.Err.Error()
	}

	return fmt.Sprintf("git %s: %s", e.Args[0], msg)
}

func (e *Error) Unwrap() error { return e.Err }

// Is makes errors.Is find ErrNotRepository.
func (e *Error) Is(target error) bool {
	return target == ErrNotRepository && e.notRepository
}

// refused reports whether git ran and ended with an error. It is false when git
// could not run or was stopped.
func refused(err error) bool {
	exitErr, ok := errors.AsType[*exec.ExitError](err)

	return ok && exitErr.Exited()
}

// stopped reports whether a signal ended git.
func stopped(err error) bool {
	exitErr, ok := errors.AsType[*exec.ExitError](err)

	return ok && !exitErr.Exited()
}

// Repo runs git inside Dir, which is a repository or one of its worktrees.
type Repo struct {
	Dir string
}

// Worktree is one entry of `git worktree list`.
type Worktree struct {
	Path string
	// Branch is the short name of the checked-out branch. It is empty when
	// HEAD is detached or the repository is bare.
	Branch   string
	Bare     bool
	Prunable bool
}

// RemoteInfo is what a remote answers about its default branch and about the
// branches that soto asked for.
type RemoteInfo struct {
	// DefaultBranch is empty when the remote has no default branch.
	DefaultBranch string
	Branches      map[string]bool
}

// run runs git in dir with the environment in environ, or with the environment
// of soto when environ is nil.
func run(ctx context.Context, dir string, environ []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = environ

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// Git removes its lock files and an incomplete worktree when it receives
	// SIGTERM. It cannot do that when it is killed at once.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	// A program that git started, such as ssh, can keep the output open after
	// git ended or was killed. Without a limit, Run would wait for it.
	cmd.WaitDelay = time.Second

	err := cmd.Run()
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return "", &Error{Args: args, Stderr: stderr.String(), Err: err}
	}

	return strings.TrimRight(stdout.String(), "\n"), nil
}

func (r Repo) read(ctx context.Context, args ...string) (string, error) {
	// Without this variable, a read can take a lock in the repository and
	// collide with another git command that the user runs.
	return run(ctx, r.Dir, append(os.Environ(), "GIT_OPTIONAL_LOCKS=0"), args...)
}

func (r Repo) write(ctx context.Context, args ...string) (string, error) {
	return run(ctx, r.Dir, nil, args...)
}

const (
	// fetchAttempts is how often soto tries a fetch. Git fails when another
	// process updates the same remote-tracking ref during the fetch, and the
	// next attempt starts from the updated ref.
	fetchAttempts = 3
	// configAttempts is how often soto tries a command that writes the config
	// file of the repository. Git fails at once when another process has the
	// lock of that file.
	configAttempts = 40
	// worktreeAttempts is how often soto tries to add a worktree. Git fails
	// when it reads the entry of a worktree that another process is adding.
	worktreeAttempts = 3
	// discardAttempts is how often soto tries to delete the directory of an
	// interrupted worktree. A program that git started can still write to it.
	discardAttempts = 40
	retryPause      = 25 * time.Millisecond
)

// writeShared runs a command that can collide with another git process in the
// same repository, and tries it again when it fails.
func (r Repo) writeShared(ctx context.Context, attempts int, args ...string) error {
	_, err := r.write(ctx, args...)

	for range attempts - 1 {
		if err == nil || ctx.Err() != nil || stopped(err) {
			break
		}

		time.Sleep(retryPause)

		_, err = r.write(ctx, args...)
	}

	return err
}

// answer turns the result of a git command that reports "no" with exit code 1
// into a boolean. Any other failure stays an error.
func answer(err error) (bool, error) {
	if err == nil {
		return true, nil
	}

	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && exitErr.ExitCode() == 1 {
		return false, nil
	}

	return false, err
}

// ValidBranchName reports whether name is a valid Git branch name.
func ValidBranchName(ctx context.Context, name string) (bool, error) {
	out, err := Repo{}.read(ctx, "check-ref-format", "--branch", name)
	if refused(err) {
		return false, nil
	}

	// The command expands references such as "@{-1}". Those are not names.
	return out == name, err
}

// readRepository runs a command that git refuses only when Dir is not a
// repository that it can use. The error then matches ErrNotRepository.
func (r Repo) readRepository(ctx context.Context, args ...string) (string, error) {
	out, err := r.read(ctx, args...)
	if gitErr, ok := errors.AsType[*Error](err); ok {
		gitErr.notRepository = refused(err)
	}

	return out, err
}

// CommonDir returns the directory that all worktrees of the repository at dir
// share.
func CommonDir(ctx context.Context, dir string) (string, error) {
	return Repo{Dir: dir}.readRepository(ctx, "rev-parse", "--path-format=absolute", "--git-common-dir")
}

// Worktrees lists the worktrees of the repository. The main worktree is first.
func (r Repo) Worktrees(ctx context.Context) ([]Worktree, error) {
	out, err := r.readRepository(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}

	var worktrees []Worktree
	var current Worktree

	for field := range strings.SplitSeq(out, "\x00") {
		if field == "" {
			if current.Path != "" {
				worktrees = append(worktrees, current)
			}
			current = Worktree{}

			continue
		}

		key, value, _ := strings.Cut(field, " ")
		switch key {
		case "worktree":
			current.Path = value
		case "branch":
			current.Branch = strings.TrimPrefix(value, "refs/heads/")
		case "bare":
			current.Bare = true
		case "prunable":
			current.Prunable = true
		}
	}

	if current.Path != "" {
		worktrees = append(worktrees, current)
	}

	return worktrees, nil
}

// Remotes returns the names of the remotes of the repository.
func (r Repo) Remotes(ctx context.Context) ([]string, error) {
	out, err := r.read(ctx, "remote")

	return strings.Fields(out), err
}

// remoteTimeout limits how long soto waits for the answer of a remote. An
// unreachable host, for example behind a VPN, can give no error for minutes.
// The limit leaves time to unlock an SSH key.
const remoteTimeout = 30 * time.Second

func (r Repo) readRemote(ctx context.Context, args ...string) (string, error) {
	limited, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()

	out, err := r.read(limited, args...)
	if err != nil && ctx.Err() == nil && limited.Err() != nil {
		return "", &Error{Args: args, Err: fmt.Errorf("no answer after %s", remoteTimeout)}
	}

	return out, err
}

// RemoteHasBranches asks the remote whether it has any branch.
func (r Repo) RemoteHasBranches(ctx context.Context, remote string) (bool, error) {
	out, err := r.readRemote(ctx, "ls-remote", "--heads", remote)

	return out != "", err
}

// LsRemote asks the remote for its default branch and for which of the given
// branches it has.
func (r Repo) LsRemote(ctx context.Context, remote string, branches ...string) (RemoteInfo, error) {
	args := []string{"ls-remote", "--symref", remote, "HEAD"}
	for _, branch := range branches {
		args = append(args, "refs/heads/"+branch)
	}

	out, err := r.readRemote(ctx, args...)
	if err != nil {
		return RemoteInfo{}, err
	}

	info := RemoteInfo{Branches: map[string]bool{}}

	for line := range strings.SplitSeq(out, "\n") {
		value, ref, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}

		if target, isSymref := strings.CutPrefix(value, "ref: refs/heads/"); isSymref {
			if ref == "HEAD" {
				info.DefaultBranch = target
			}

			continue
		}

		if branch, isBranch := strings.CutPrefix(ref, "refs/heads/"); isBranch {
			info.Branches[branch] = true
		}
	}

	return info, nil
}

// Fetch fetches the given branches and makes sure that each one has a
// remote-tracking ref afterwards.
func (r Repo) Fetch(ctx context.Context, remote string, branches ...string) error {
	if len(branches) == 0 {
		return nil
	}

	if err := r.fetch(ctx, remote, branches); err != nil {
		return err
	}

	var missing []string
	for _, branch := range branches {
		exists, err := r.RefExists(ctx, RemoteRef(remote, branch))
		if err != nil {
			return err
		}

		if !exists {
			missing = append(missing, branch)
		}
	}

	if len(missing) == 0 {
		return nil
	}

	// A clone made with --single-branch or --depth fetches only its
	// configured branches, so the fetch above created no ref for the others.
	for _, branch := range missing {
		if err := r.writeShared(ctx, configAttempts, "remote", "set-branches", "--add", "--end-of-options", remote, branch); err != nil {
			return err
		}
	}

	return r.fetch(ctx, remote, missing)
}

func (r Repo) fetch(ctx context.Context, remote string, branches []string) error {
	args := []string{"fetch", "--quiet", remote}

	// Git prefers a tag when the remote has a tag and a branch with the same
	// short name. The remote chooses the name of its default branch, and a short
	// name that starts with "-" would be an option.
	for _, branch := range branches {
		args = append(args, LocalRef(branch))
	}

	return r.writeShared(ctx, fetchAttempts, args...)
}

// LocalRef returns the full ref name of a local branch.
func LocalRef(branch string) string { return "refs/heads/" + branch }

// RemoteRef returns the full name of the remote-tracking ref of a branch.
func RemoteRef(remote, branch string) string {
	return "refs/remotes/" + remote + "/" + branch
}

// RefExists reports whether the full ref name exists in the repository.
func (r Repo) RefExists(ctx context.Context, ref string) (bool, error) {
	_, err := r.read(ctx, "show-ref", "--verify", "--quiet", ref)

	return answer(err)
}

// ResolveCommit returns the commit that ref names. The boolean is false when
// ref does not resolve to a commit.
func (r Repo) ResolveCommit(ctx context.Context, ref string) (string, bool, error) {
	out, err := r.read(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	ok, err := answer(err)

	return out, ok, err
}

// RemoteDefaultBranch returns the default branch that Git recorded locally for
// the remote. The boolean is false when there is no record.
func (r Repo) RemoteDefaultBranch(ctx context.Context, remote string) (string, bool, error) {
	return r.symbolicRef(ctx, RemoteRef(remote, "HEAD"), RemoteRef(remote, ""))
}

// symbolicRef returns the target of a symbolic ref without the prefix. The
// boolean is false when the ref is not symbolic or its target has another
// prefix.
func (r Repo) symbolicRef(ctx context.Context, ref, prefix string) (string, bool, error) {
	// The option --short would print "heads/<branch>" when a tag has the same
	// name.
	out, err := r.read(ctx, "symbolic-ref", "--quiet", ref)

	symbolic, err := answer(err)
	if err != nil || !symbolic {
		return "", false, err
	}

	target, ok := strings.CutPrefix(out, prefix)
	if !ok {
		return "", false, nil
	}

	return target, true, nil
}

// SetRemoteDefaultBranch records the default branch of the remote locally. The
// remote-tracking ref of the branch must exist.
func (r Repo) SetRemoteDefaultBranch(ctx context.Context, remote, branch string) error {
	_, err := r.write(ctx, "remote", "set-head", "--end-of-options", remote, branch)

	return err
}

// CurrentBranch returns the branch that is checked out in Dir. The boolean is
// false when HEAD is detached.
func (r Repo) CurrentBranch(ctx context.Context) (string, bool, error) {
	return r.symbolicRef(ctx, "HEAD", LocalRef(""))
}

// AddWorktree adds a worktree at dir for an existing local branch. dir must
// not exist or must be empty: when git is stopped, AddWorktree deletes dir,
// because Git reports an incomplete worktree like a complete one.
func (r Repo) AddWorktree(ctx context.Context, dir, branch string) error {
	err := r.writeShared(ctx, worktreeAttempts, "worktree", "add", dir, branch)
	if !stopped(err) {
		return err
	}

	// ctx is canceled in the usual case, and the cleanup must still run.
	return errors.Join(err, r.discardWorktree(context.WithoutCancel(ctx), dir))
}

func (r Repo) discardWorktree(ctx context.Context, dir string) error {
	// Git locks a worktree while it adds it, and removes a locked worktree only
	// when the option is given twice. The command fails when Git already
	// removed its entry of the worktree.
	_, _ = r.write(ctx, "worktree", "remove", "--force", "--force", dir)

	err := os.RemoveAll(dir)

	for range discardAttempts - 1 {
		if err == nil {
			break
		}

		time.Sleep(retryPause)

		err = os.RemoveAll(dir)
	}

	return err
}

// AddTrackingWorktree adds a worktree at dir on a new local branch that tracks
// the branch with the same name on the remote.
func (r Repo) AddTrackingWorktree(ctx context.Context, dir, branch, remote string) error {
	start := RemoteRef(remote, branch)

	// With --track, Git writes the upstream to the config file in the same
	// command. If that file is locked, the command fails after it created the
	// branch, and a second attempt cannot create it again.
	if err := r.createBranch(ctx, branch, start); err != nil {
		return err
	}

	if err := r.writeShared(ctx, configAttempts, "branch", "--quiet", "--set-upstream-to="+start, branch); err != nil {
		return err
	}

	return r.AddWorktree(ctx, dir, branch)
}

// AddNewBranchWorktree adds a worktree at dir on a new branch that starts at
// start and has no upstream.
func (r Repo) AddNewBranchWorktree(ctx context.Context, dir, branch, start string) error {
	// With "git worktree add -b", a second attempt would fail because the first
	// one already created the branch.
	if err := r.createBranch(ctx, branch, start); err != nil {
		return err
	}

	return r.AddWorktree(ctx, dir, branch)
}

func (r Repo) createBranch(ctx context.Context, branch, start string) error {
	_, err := r.write(ctx, "branch", "--no-track", branch, start)

	return err
}

// RemoveWorktree removes the worktree at dir. With force, Git also removes a
// worktree that has changes or untracked files.
func (r Repo) RemoveWorktree(ctx context.Context, dir string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}

	_, err := r.write(ctx, append(args, dir)...)

	return err
}

// IsDirty reports whether the worktree at Dir has uncommitted changes or
// untracked files.
func (r Repo) IsDirty(ctx context.Context) (bool, error) {
	// The option overrides status.showUntrackedFiles, which can hide untracked
	// files that a removal would delete.
	out, err := r.read(ctx, "status", "--porcelain", "--untracked-files=normal")

	return out != "", err
}

// HasSubmodules reports whether the worktree at Dir has initialized
// submodules. Git keeps their repositories in the Git directory of the
// worktree, and deletes them together with the worktree.
func (r Repo) HasSubmodules(ctx context.Context) (bool, error) {
	dir, err := r.read(ctx, "rev-parse", "--path-format=absolute", "--git-path", "modules")
	if err != nil {
		return false, err
	}

	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	return len(entries) > 0, err
}

// DeleteBranch deletes a local branch, also when it has unmerged commits.
func (r Repo) DeleteBranch(ctx context.Context, branch string) error {
	_, err := r.write(ctx, "branch", "-D", branch)

	return err
}

// IsAncestor reports whether commit is reachable from tip.
func (r Repo) IsAncestor(ctx context.Context, commit, tip string) (bool, error) {
	_, err := r.read(ctx, "merge-base", "--is-ancestor", commit, tip)

	return answer(err)
}

// Upstream returns the full ref name of the upstream of a local branch. The
// boolean is false when the branch has no upstream or the upstream is gone.
func (r Repo) Upstream(ctx context.Context, branch string) (string, bool, error) {
	out, err := r.read(ctx, "rev-parse", "--verify", "--quiet", "--symbolic-full-name", "--end-of-options", branch+"@{upstream}")

	ok, err := answer(err)

	return out, ok && out != "", err
}

// MergeAddsNothing reports whether merging branch into base would leave the
// content of base unchanged. That is the case for a branch whose changes
// reached base through a squash or a rebase.
func (r Repo) MergeAddsNothing(ctx context.Context, base, branch string) (bool, error) {
	// Git refuses to merge histories that have no commit in common.
	_, err := r.read(ctx, "merge-base", base, branch)

	related, err := answer(err)
	if err != nil || !related {
		return false, err
	}

	out, err := r.read(ctx, "merge-tree", "--write-tree", base, branch)

	// Exit code 1 means that the merge has conflicts.
	clean, err := answer(err)
	if err != nil || !clean {
		return false, err
	}

	baseTree, err := r.read(ctx, "rev-parse", "--verify", "--end-of-options", base+"^{tree}")
	if err != nil {
		return false, err
	}

	mergedTree, _, _ := strings.Cut(out, "\n")

	return mergedTree == baseTree, nil
}

// Branches returns the names of the local branches and of the branches that
// Git knows on the remote.
func (r Repo) Branches(ctx context.Context, remote string) (local, onRemote []string, err error) {
	out, err := r.read(ctx, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes/"+remote)
	if err != nil {
		return nil, nil, err
	}

	for ref := range strings.SplitSeq(out, "\n") {
		if branch, ok := strings.CutPrefix(ref, LocalRef("")); ok {
			local = append(local, branch)

			continue
		}

		if branch, ok := strings.CutPrefix(ref, RemoteRef(remote, "")); ok && branch != "HEAD" {
			onRemote = append(onRemote, branch)
		}
	}

	return local, onRemote, nil
}

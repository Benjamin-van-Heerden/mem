package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// InternalEnv marks every Git command mem runs, so mem's own Git hooks stay quiet for mem's commits and rebases.
const InternalEnv = "MEM_GIT"

func Run(ctx context.Context, dir string, args ...string) (string, error) {
	return RunEnv(ctx, dir, nil, args...)
}

// RunEnv runs git with extra environment variables such as "NAME=value".
func RunEnv(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(append(os.Environ(), "GIT_TERMINAL_PROMPT=0", InternalEnv+"=1"), env...)
	// When the context ends, Git is killed, but a hook it started keeps the output pipes open: without a limit mem
	// would wait for the hook all the same.
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// ErrWaitDelay means Git itself succeeded and something it started still held its output open.
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return strings.TrimSpace(stdout.String()), fmt.Errorf("git %s: %s", args[0], message)
	}
	return strings.TrimRight(stdout.String(), "\r\n"), nil
}

func Toplevel(ctx context.Context, dir string) (string, error) {
	root, err := Run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("%s is not inside a Git repository", dir)
	}
	return root, nil
}

// MainCheckout is the repository's main working tree when root is a linked worktree, and "" otherwise.
func MainCheckout(ctx context.Context, root string) string {
	dirs, err := Run(ctx, root, "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir")
	if err != nil {
		return ""
	}
	parts := strings.Split(dirs, "\n")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == strings.TrimSpace(parts[1]) {
		return ""
	}
	list, err := Run(ctx, root, "worktree", "list", "--porcelain")
	if err != nil {
		return ""
	}
	first, _, _ := strings.Cut(list, "\n")
	return strings.TrimSpace(strings.TrimPrefix(first, "worktree "))
}

// Worktrees lists the paths of every working tree of the repository, the main one first; just root when Git cannot
// list them.
func Worktrees(ctx context.Context, root string) []string {
	list, err := Run(ctx, root, "worktree", "list", "--porcelain")
	if err != nil {
		return []string{root}
	}
	var paths []string
	for line := range strings.SplitSeq(list, "\n") {
		if path, ok := strings.CutPrefix(line, "worktree "); ok {
			paths = append(paths, strings.TrimSpace(path))
		}
	}
	if len(paths) == 0 {
		return []string{root}
	}
	return paths
}

func CurrentBranch(ctx context.Context, root string) string {
	branch, _ := Run(ctx, root, "branch", "--show-current")
	return branch
}

func UserName(ctx context.Context, root string) string {
	name, _ := Run(ctx, root, "config", "user.name")
	return name
}

func UserEmail(ctx context.Context, root string) string {
	email, _ := Run(ctx, root, "config", "user.email")
	return email
}

const PushTimeout = 30 * time.Second

// ErrPush reports that CommitPaths committed but could not push.
var ErrPush = errors.New("push failed")

// ErrRemoteAhead reports a push the remote rejected because it has commits this checkout does not have yet.
var ErrRemoteAhead = errors.New("the remote has commits this checkout does not have yet")

// Commit commits only the given paths, leaving any other changes in the
// working tree and index untouched.
func Commit(ctx context.Context, root, message string, paths ...string) error {
	// A path already taken out of the index (git rm, or the old side of git mv) has nothing left to stage and git add
	// rejects it, while git commit still records its removal; a path that matches nothing at all fails in git commit.
	var stage []string
	for _, path := range paths {
		if present(ctx, root, path) {
			stage = append(stage, path)
		}
	}
	if len(stage) > 0 {
		if _, err := Run(ctx, root, append([]string{"add", "--all", "--"}, stage...)...); err != nil {
			return err
		}
	}
	_, err := Run(ctx, root, append([]string{"commit", "--quiet", "-m", message, "--"}, paths...)...)
	return err
}

// present reports whether a path exists in the working tree or the index.
func present(ctx context.Context, root, path string) bool {
	if _, err := os.Lstat(filepath.Join(root, path)); err == nil {
		return true
	}
	tracked, err := Run(ctx, root, "ls-files", "--", path)
	return err == nil && tracked != ""
}

// Known reports whether a path holds anything Git could commit: it exists in the working tree or the index, or it is
// in HEAD, so its removal can be recorded. A path that is none of these makes git commit fail.
func Known(ctx context.Context, root, path string) bool {
	if present(ctx, root, path) {
		return true
	}
	committed, err := Run(ctx, root, "ls-tree", "--name-only", "HEAD", "--", path)
	return err == nil && committed != ""
}

// CommitAll commits every change in the working tree, new files included and ignored files excepted.
func CommitAll(ctx context.Context, root, message string) error {
	if _, err := Run(ctx, root, "add", "--all"); err != nil {
		return err
	}
	_, err := Run(ctx, root, "commit", "--quiet", "-m", message)
	return err
}

// Push pushes branch to the branch of the same name on remote within PushTimeout. The destination is spelled out:
// a bare `git push` goes wherever the branch's tracking and push.default settings say, which for a branch created
// from origin/main is production. Failures wrap ErrPush.
func Push(ctx context.Context, root, remote, branch string) error {
	pushCtx, cancel := context.WithTimeout(ctx, PushTimeout)
	defer cancel()
	if _, err := Run(pushCtx, root, "push", "--quiet", remote, "refs/heads/"+branch+":refs/heads/"+branch); err != nil {
		switch {
		case pushCtx.Err() != nil:
			// A pre-push hook runs inside the push and counts toward the limit.
			err = fmt.Errorf("the push did not finish within %s; a slow pre-push hook counts toward that", PushTimeout)
		case strings.Contains(err.Error(), "(fetch first)") || strings.Contains(err.Error(), "(non-fast-forward)"):
			err = ErrRemoteAhead
		}
		return pushError{err}
	}
	return nil
}

// pushError matches ErrPush and reads as its cause alone.
type pushError struct{ cause error }

func (e pushError) Error() string        { return e.cause.Error() }
func (e pushError) Is(target error) bool { return target == ErrPush }
func (e pushError) Unwrap() error        { return e.cause }

// CommitPaths commits only the given paths, then pushes when the branch has a
// counterpart of the same name on remote. A failed or timed-out push wraps ErrPush; the commit is kept.
func CommitPaths(ctx context.Context, root, remote, message string, paths ...string) (pushed bool, err error) {
	if err := Commit(ctx, root, message, paths...); err != nil {
		return false, err
	}
	branch := CurrentBranch(ctx, root)
	if _, err := Run(ctx, root, "rev-parse", "--verify", "--quiet", "refs/remotes/"+remote+"/"+branch); branch == "" || err != nil {
		return false, nil
	}
	if err := Push(ctx, root, remote, branch); err != nil {
		return false, err
	}
	return true, nil
}

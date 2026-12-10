package converge

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
)

// clones returns two checkouts of dev sharing a bare remote; the second is the project under test.
func clones(t *testing.T) (other string, p project.Project) {
	t.Helper()
	base := t.TempDir()
	run(t, base, "init", "--quiet", "--bare", "remote.git")
	other = filepath.Join(base, "other")
	run(t, base, "init", "--quiet", "-b", "dev", other)
	identify(t, other)
	write(t, other, "shared.txt", "base\n")
	run(t, other, "add", ".")
	run(t, other, "commit", "--quiet", "-m", "init")
	run(t, other, "remote", "add", "origin", filepath.Join(base, "remote.git"))
	run(t, other, "push", "--quiet", "-u", "origin", "dev")
	mine := filepath.Join(base, "mine")
	run(t, base, "clone", "--quiet", "-b", "dev", filepath.Join(base, "remote.git"), mine)
	identify(t, mine)
	return other, project.Project{Root: mine, Config: project.Config{Git: project.GitConfig{Remote: "origin", Development: "dev"}}}
}

func pushChange(t *testing.T, dir, file, content string) {
	t.Helper()
	write(t, dir, file, content)
	run(t, dir, "add", ".")
	run(t, dir, "commit", "--quiet", "-m", "change "+file)
	run(t, dir, "push", "--quiet")
}

func TestSyncFastForwardsCleanCheckout(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	pushChange(t, other, "shared.txt", "theirs\n")
	r := Sync(context.Background(), p)
	if r.Behind != 0 || len(r.Done) != 1 || len(r.Nudges) != 0 {
		t.Fatalf("report = %+v", r)
	}
}

func TestPushPublishesCommitsRebasedOntoIncomingWork(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	pushChange(t, other, "theirs.txt", "theirs\n")
	write(t, p.Root, "mine.txt", "mine\n")
	run(t, p.Root, "add", ".")
	run(t, p.Root, "commit", "--quiet", "-m", "mine")
	ctx := context.Background()
	r := Push(ctx, p, Sync(ctx, p))
	if r.Ahead != 0 || len(r.Nudges) != 0 || !strings.Contains(strings.Join(r.Done, "\n"), "Pushed 1 commit(s) to origin/dev.") {
		t.Fatalf("report = %+v", r)
	}
	if remote := run(t, p.Root, "rev-parse", "origin/dev"); remote != run(t, p.Root, "rev-parse", "HEAD") {
		t.Fatalf("origin/dev is %s, not HEAD", remote)
	}
}

func TestSyncRebasesUnpushedCommitsOntoIncomingWork(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	pushChange(t, other, "theirs.txt", "theirs\n")
	write(t, p.Root, "mine.txt", "mine\n")
	run(t, p.Root, "add", ".")
	run(t, p.Root, "commit", "--quiet", "-m", "mine")
	r := Sync(context.Background(), p)
	if r.Ahead != 1 || r.Behind != 0 {
		t.Fatalf("after rebase ahead=%d behind=%d; report %+v", r.Ahead, r.Behind, r)
	}
	if !strings.Contains(strings.Join(r.Nudges, " "), "not pushed") {
		t.Fatalf("no push nudge: %v", r.Nudges)
	}
}

func TestSyncAbortsConflictingRebaseAndLeavesCheckoutUnchanged(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	pushChange(t, other, "shared.txt", "theirs\n")
	write(t, p.Root, "shared.txt", "mine\n")
	run(t, p.Root, "commit", "--quiet", "-am", "mine")
	head := run(t, p.Root, "rev-parse", "HEAD")
	r := Sync(context.Background(), p)
	if got := run(t, p.Root, "rev-parse", "HEAD"); got != head {
		t.Fatal("HEAD moved after an aborted rebase")
	}
	if _, err := os.Stat(filepath.Join(p.Root, ".git", "rebase-merge")); err == nil {
		t.Fatal("rebase left in progress")
	}
	if !strings.Contains(strings.Join(r.Nudges, " "), "conflicts") {
		t.Fatalf("no conflict nudge: %v", r.Nudges)
	}
}

func TestSyncKeepsOverlappingUncommittedWork(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	pushChange(t, other, "shared.txt", "theirs\n")
	write(t, p.Root, "shared.txt", "work in progress\n")
	r := Sync(context.Background(), p)
	data, _ := os.ReadFile(filepath.Join(p.Root, "shared.txt"))
	if string(data) != "work in progress\n" || r.Behind != 1 || len(r.Nudges) == 0 {
		t.Fatalf("content %q, report %+v", data, r)
	}
}

func identify(t *testing.T, dir string) {
	run(t, dir, "config", "user.name", "Test")
	run(t, dir, "config", "user.email", "test@example.com")
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git.Run(context.Background(), dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, rel), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLocalNudgesWhenUncommittedWorkGrowsLarge(t *testing.T) {
	t.Parallel()
	_, p := clones(t)
	for i := range largeFiles {
		write(t, p.Root, fmt.Sprintf("f%d.go", i), "package f\n")
	}
	write(t, p.Root, "notes.md", strings.Repeat("docs\n", 2000))
	if r := Local(context.Background(), p); len(r.Nudges) != 0 {
		t.Fatalf("nudged below the threshold: %v", r.Nudges)
	}
	write(t, p.Root, "one_more.go", "package f\n")
	if r := Local(context.Background(), p); !strings.Contains(strings.Join(r.Nudges, " "), "Commit the finished") {
		t.Fatalf("no nudge for large uncommitted work: %v", r.Nudges)
	}
}

func TestPushCatchesUpWithWorkPushedDuringThePushAndRetries(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	write(t, p.Root, "mine.txt", "mine\n")
	run(t, p.Root, "add", ".")
	run(t, p.Root, "commit", "--quiet", "-m", "mine")
	ctx := context.Background()
	r := Sync(ctx, p)
	pushChange(t, other, "theirs.txt", "theirs\n")
	r = Push(ctx, p, r)
	if len(r.Nudges) != 0 || r.Ahead != 0 || !strings.Contains(strings.Join(r.Done, "\n"), "moved on during the push") {
		t.Fatalf("report = %+v", r)
	}
	if remote := run(t, p.Root, "rev-parse", "origin/dev"); remote != run(t, p.Root, "rev-parse", "HEAD") {
		t.Fatalf("origin/dev is %s, not HEAD", remote)
	}
	if files := run(t, p.Root, "ls-tree", "--name-only", "origin/dev"); !strings.Contains(files, "mine.txt") || !strings.Contains(files, "theirs.txt") {
		t.Fatalf("origin/dev lacks a side's work: %s", files)
	}
}

func TestPushStopsWhenWorkPushedDuringThePushConflicts(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	write(t, p.Root, "shared.txt", "mine\n")
	run(t, p.Root, "commit", "--quiet", "-am", "mine")
	head := run(t, p.Root, "rev-parse", "HEAD")
	ctx := context.Background()
	r := Sync(ctx, p)
	pushChange(t, other, "shared.txt", "theirs\n")
	r = Push(ctx, p, r)
	if !strings.Contains(strings.Join(r.Nudges, " "), "conflicts") {
		t.Fatalf("no conflict nudge: %+v", r)
	}
	if got := run(t, p.Root, "rev-parse", "HEAD"); got != head {
		t.Fatal("HEAD moved after the conflicting catch-up")
	}
}

func TestSyncKeepsALocalMergeCommitInsteadOfRebasingIt(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	run(t, p.Root, "switch", "--quiet", "-c", "released")
	write(t, p.Root, "released.txt", "released\n")
	run(t, p.Root, "add", ".")
	run(t, p.Root, "commit", "--quiet", "-m", "released work")
	run(t, p.Root, "switch", "--quiet", "dev")
	run(t, p.Root, "merge", "--quiet", "--no-ff", "-m", "Merge released work", "released")
	pushChange(t, other, "theirs.txt", "theirs\n")
	head := run(t, p.Root, "rev-parse", "HEAD")

	r := Sync(context.Background(), p)
	if got := run(t, p.Root, "rev-parse", "HEAD"); got != head {
		t.Fatal("sync rewrote the local merge")
	}
	if !strings.Contains(strings.Join(r.Nudges, " "), "include a merge that rebasing would flatten") || !strings.Contains(strings.Join(r.Nudges, " "), "git merge --no-ff origin/dev") {
		t.Fatalf("no merge nudge: %v", r.Nudges)
	}
}

func TestSyncNeitherFollowsNorRestoresARewrittenDevelopmentBranch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	other, p := clones(t)
	pushChange(t, other, "kept.txt", "kept\n")
	run(t, p.Root, "pull", "--quiet")
	had := run(t, p.Root, "rev-parse", "HEAD")

	// A teammate drops that commit from development and force-pushes another in its place.
	run(t, other, "reset", "--quiet", "--hard", "HEAD~1")
	write(t, other, "instead.txt", "instead\n")
	run(t, other, "add", ".")
	run(t, other, "commit", "--quiet", "-m", "instead")
	run(t, other, "push", "--quiet", "--force")
	rewritten := run(t, other, "rev-parse", "HEAD")

	// The second run fetches nothing new and must still know: the rewrite is not settled yet.
	for run := 1; run <= 2; run++ {
		r := Push(ctx, p, Sync(ctx, p))
		if !nudged(r, "origin/dev was rewritten (force-pushed): 1 commit(s) this checkout got from it are no longer on it") || !nudged(r, "change kept.txt") || len(r.Done) > 0 {
			t.Fatalf("run %d: report = %+v", run, r)
		}
	}
	if now := run(t, p.Root, "rev-parse", "HEAD"); now != had {
		t.Fatalf("the checkout followed the rewrite: %s, was %s", now, had)
	}
	if now := run(t, p.Root, "ls-remote", "origin", "refs/heads/dev"); !strings.HasPrefix(now, rewritten) {
		t.Fatalf("the dropped commit was pushed back: %s", now)
	}
}

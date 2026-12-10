package converge

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
)

// featureBranch starts a branch named feature in p with one commit of its own.
func featureBranch(t *testing.T, p string) {
	t.Helper()
	run(t, p, "switch", "--quiet", "-c", "feature")
	write(t, p, "feature.txt", "feature\n")
	run(t, p, "add", ".")
	run(t, p, "commit", "--quiet", "-m", "feature work")
}

func TestSyncRebasesAnUnpushedFeatureBranchOntoNewDevelopment(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	featureBranch(t, p.Root)
	pushChange(t, other, "theirs.txt", "theirs\n")

	r := Sync(context.Background(), p)
	if !strings.Contains(strings.Join(r.Done, "\n"), "Rebased feature onto origin/dev (1 new commit(s)). Run the tests") || nudged(r, "behind") {
		t.Fatalf("report = %+v", r)
	}
	if _, err := runErr(p.Root, "merge-base", "--is-ancestor", "origin/dev", "HEAD"); err != nil {
		t.Fatal("feature does not contain the new development commit")
	}
}

func TestSyncForcePushesTheUsersOwnFeatureBranchAndOtherCheckoutsCatchUp(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	other, p := clones(t)
	featureBranch(t, p.Root)
	run(t, p.Root, "push", "--quiet", "-u", "origin", "feature")

	// A second checkout of the same person, holding the branch and a commit of its own.
	laptop := filepath.Join(filepath.Dir(p.Root), "laptop")
	run(t, filepath.Dir(p.Root), "clone", "--quiet", "-b", "feature", filepath.Join(filepath.Dir(p.Root), "remote.git"), laptop)
	identify(t, laptop)
	write(t, laptop, "laptop.txt", "laptop\n")
	run(t, laptop, "add", ".")
	run(t, laptop, "commit", "--quiet", "-m", "laptop work")

	pushChange(t, other, "theirs.txt", "theirs\n")
	r := Sync(ctx, p)
	if !strings.Contains(strings.Join(r.Done, "\n"), "Pushed the rebased feature to origin") || nudged(r, "behind") || nudged(r, "refused") {
		t.Fatalf("report = %+v", r)
	}
	if run(t, p.Root, "rev-parse", "origin/feature") != run(t, p.Root, "rev-parse", "HEAD") {
		t.Fatal("origin/feature is not the rebased branch")
	}

	lp := p
	lp.Root = laptop
	lr := Sync(ctx, lp)
	log := run(t, laptop, "log", "--format=%s", "origin/dev..HEAD")
	if log != "laptop work\nfeature work" {
		t.Fatalf("laptop history after catching up:\n%s\nreport = %+v", log, lr)
	}
}

func TestSyncLeavesAFeatureBranchUnchangedWhenTheRebaseWouldConflict(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	run(t, p.Root, "switch", "--quiet", "-c", "feature")
	write(t, p.Root, "shared.txt", "mine\n")
	run(t, p.Root, "commit", "--quiet", "-am", "mine")
	before := run(t, p.Root, "rev-parse", "HEAD")
	pushChange(t, other, "shared.txt", "theirs\n")

	r := Sync(context.Background(), p)
	if !nudged(r, "would conflict in shared.txt, so mem left it unchanged") || nudged(r, "--ff-only") || len(r.Done) != 0 {
		t.Fatalf("report = %+v", r)
	}
	if after := run(t, p.Root, "rev-parse", "HEAD"); after != before {
		t.Fatal("the conflicting rebase changed the branch")
	}
	if reasons := strings.Join(r.Unsettled(), "; "); !strings.Contains(reasons, "feature does not contain 1 commit(s) from origin/dev yet") {
		t.Fatalf("unsettled = %q", reasons)
	}
}

func TestSyncDoesNotRewriteAFeatureBranchOthersCommittedTo(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	featureBranch(t, p.Root)
	run(t, p.Root, "push", "--quiet", "-u", "origin", "feature")
	run(t, other, "fetch", "--quiet")
	run(t, other, "switch", "--quiet", "feature")
	write(t, other, "ann.txt", "ann\n")
	run(t, other, "add", ".")
	run(t, other, "-c", "user.email=ann@example.com", "commit", "--quiet", "-m", "ann's work")
	run(t, other, "push", "--quiet")
	run(t, other, "switch", "--quiet", "dev")
	pushChange(t, other, "theirs.txt", "theirs\n")

	r := Sync(context.Background(), p)
	if !nudged(r, "also has commits by ann@example.com, so mem does not rewrite it") || strings.Contains(strings.Join(r.Done, "\n"), "Rebased") {
		t.Fatalf("report = %+v", r)
	}
	if run(t, p.Root, "rev-parse", "origin/feature") != run(t, p.Root, "rev-parse", "HEAD") {
		t.Fatal("the shared branch was rewritten")
	}
}

func runErr(dir string, args ...string) (string, error) {
	return git.Run(context.Background(), dir, args...)
}

func nudged(r Report, text string) bool {
	return strings.Contains(strings.Join(r.Nudges, "\n"), text)
}

func TestSyncDoesNotRestoreACommitDroppedFromARewrittenBranch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	_, p := clones(t)
	featureBranch(t, p.Root)
	write(t, p.Root, "dropped.txt", "dropped\n")
	run(t, p.Root, "add", ".")
	run(t, p.Root, "commit", "--quiet", "-m", "dropped work")
	run(t, p.Root, "push", "--quiet", "-u", "origin", "feature")

	laptop := filepath.Join(filepath.Dir(p.Root), "laptop")
	run(t, filepath.Dir(p.Root), "clone", "--quiet", "-b", "feature", filepath.Join(filepath.Dir(p.Root), "remote.git"), laptop)
	identify(t, laptop)
	write(t, laptop, "laptop.txt", "laptop\n")
	run(t, laptop, "add", ".")
	run(t, laptop, "commit", "--quiet", "-m", "laptop work")

	// Rewritten elsewhere: the last commit is dropped and the branch force-pushed.
	run(t, p.Root, "reset", "--quiet", "--hard", "HEAD~1")
	run(t, p.Root, "push", "--quiet", "--force", "origin", "feature")

	lp := p
	lp.Root = laptop
	Sync(ctx, lp)
	if log := run(t, laptop, "log", "--format=%s", "origin/dev..HEAD"); log != "laptop work\nfeature work" {
		t.Fatalf("laptop history after catching up with the rewritten branch:\n%s", log)
	}
}

func TestSyncLeavesAFeatureBranchWithAMergeUnrebased(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	featureBranch(t, p.Root)
	pushChange(t, other, "first.txt", "first\n")
	run(t, p.Root, "fetch", "--quiet")
	run(t, p.Root, "merge", "--quiet", "--no-ff", "-m", "Merge dev", "origin/dev")
	pushChange(t, other, "second.txt", "second\n")
	head := run(t, p.Root, "rev-parse", "HEAD")

	r := Sync(context.Background(), p)
	if got := run(t, p.Root, "rev-parse", "HEAD"); got != head {
		t.Fatal("sync rebased a feature branch that holds a merge")
	}
	if !nudged(r, "include a merge that rebasing would flatten") {
		t.Fatalf("report = %+v", r)
	}
}

func TestSyncNeitherRebasesNorPushesASingleBranchProjectsBase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	other, p := clones(t)
	p.Config.Git.SingleBranch, p.Config.Git.Base = true, "main"
	run(t, other, "push", "--quiet", "origin", "dev:main")
	pushChange(t, other, "dev.txt", "dev\n")
	run(t, p.Root, "fetch", "--quiet")
	run(t, p.Root, "switch", "--quiet", "-c", "main", "--track", "origin/main")
	write(t, p.Root, "mirror.txt", "mirror\n")
	run(t, p.Root, "add", ".")
	run(t, p.Root, "commit", "--quiet", "-m", "commit on the base")
	head := run(t, p.Root, "rev-parse", "HEAD")
	remoteMain := run(t, p.Root, "rev-parse", "origin/main")

	r := Push(ctx, p, Sync(ctx, p))
	if got := run(t, p.Root, "rev-parse", "HEAD"); got != head {
		t.Fatal("sync rebased the base branch onto development")
	}
	if got, _ := runErr(p.Root, "ls-remote", "origin", "refs/heads/main"); !strings.HasPrefix(got, remoteMain) {
		t.Fatalf("the base branch was pushed: %s", got)
	}
	if !nudged(r, "You are on main, the base branch") {
		t.Fatalf("report = %+v", r)
	}
}

func TestSyncLeavesAStagedProjectsBaseOffDevelopment(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	other, p := clones(t)
	p.Config.Git.Staging, p.Config.Git.Production, p.Config.Git.Base = "test", "main", "upstream"
	run(t, other, "push", "--quiet", "origin", "dev:upstream")
	pushChange(t, other, "dev.txt", "dev\n")
	run(t, p.Root, "fetch", "--quiet")
	run(t, p.Root, "switch", "--quiet", "-c", "upstream", "--track", "origin/upstream")
	// Pushed and all the user's own, which is the case a feature branch would be force-pushed in.
	write(t, p.Root, "released.txt", "released\n")
	run(t, p.Root, "add", ".")
	run(t, p.Root, "commit", "--quiet", "-m", "released code")
	run(t, p.Root, "push", "--quiet")
	head := run(t, p.Root, "rev-parse", "HEAD")

	r := Sync(ctx, p)
	if got := run(t, p.Root, "rev-parse", "HEAD"); got != head {
		t.Fatal("sync rebased the base branch onto development")
	}
	if got, _ := runErr(p.Root, "ls-remote", "origin", "refs/heads/upstream"); !strings.HasPrefix(got, head) {
		t.Fatalf("the base branch was force-pushed: %s", got)
	}
	if !nudged(r, "You are on upstream, the base branch") || nudged(r, "bring origin/dev into it") {
		t.Fatalf("report = %+v", r)
	}
	if reasons := r.Unsettled(); len(reasons) != 0 {
		t.Fatalf("Unsettled() = %v", reasons)
	}
}

func TestSyncKeepsThePromotionNudgeWhenTheBaseIsAStage(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	p.Config.Git.Staging, p.Config.Git.Production, p.Config.Git.Base = "test", "main", "main"
	run(t, other, "push", "--quiet", "origin", "dev:main")
	run(t, p.Root, "fetch", "--quiet")
	run(t, p.Root, "switch", "--quiet", "-c", "main", "--track", "origin/main")

	r := Sync(context.Background(), p)
	if !nudged(r, "only moves by `mem promote`") || nudged(r, "the base branch") {
		t.Fatalf("report = %+v", r)
	}
}

func TestSyncRecognisesASquashMergedFeatureBranchInsteadOfRebasingIt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	other, p := clones(t)
	// Two commits on the same line, so replaying them onto the squash commit would conflict.
	run(t, p.Root, "switch", "--quiet", "-c", "feature")
	for _, content := range []string{"two\n", "three\n"} {
		write(t, p.Root, "shared.txt", content)
		run(t, p.Root, "commit", "--quiet", "-am", "shared: "+content)
	}
	run(t, p.Root, "push", "--quiet", "-u", "origin", "feature")
	head := run(t, p.Root, "rev-parse", "HEAD")

	run(t, other, "fetch", "--quiet", "origin")
	run(t, other, "merge", "--quiet", "--squash", "origin/feature")
	run(t, other, "commit", "--quiet", "-m", "Feature (squashed)")
	run(t, other, "push", "--quiet")

	r := Sync(ctx, p)
	if run(t, p.Root, "rev-parse", "HEAD") != head {
		t.Fatal("sync rewrote a branch whose changes are already in development")
	}
	if !r.Landed || !nudged(r, "already in origin/dev") || !nudged(r, "`git branch -D feature`") || !nudged(r, "`git push origin --delete feature`") || nudged(r, "conflict") || nudged(r, "not yet in dev") {
		t.Fatalf("report = %+v", r)
	}

	run(t, other, "push", "--quiet", "origin", "--delete", "feature")
	r = Sync(ctx, p)
	if !nudged(r, "`git branch -D feature`") || nudged(r, "`git branch -d feature`") || nudged(r, "push origin --delete") || nudged(r, "no remote counterpart") {
		t.Fatalf("report after the remote branch was deleted = %+v", r)
	}
}

func TestSyncGivesTheFastForwardMergeForAFeatureBranchContainingDevelopment(t *testing.T) {
	t.Parallel()
	_, p := clones(t)
	featureBranch(t, p.Root)
	run(t, p.Root, "push", "--quiet", "-u", "origin", "feature")

	r := Sync(context.Background(), p)
	want := "You are on feature, which has 1 commit(s) not yet in dev. Tell the user; merge it into dev soon so everyone works on the same code. It contains all of origin/dev, so with their agreement merge it as a fast-forward: `git switch dev`, `mem sync`, `git merge --ff-only feature`, `mem sync` (which pushes dev), then delete the branch (`git branch -d feature`) and its copy on origin (`git push origin --delete feature`). If the branch has a pull request, merge that instead."
	if !nudged(r, want) {
		t.Fatalf("report = %+v", r)
	}
}

func TestSyncDoesNotForcePushOverCommitsOfTheBranchItCouldNotBringIn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	other, p := clones(t)
	featureBranch(t, p.Root)
	run(t, p.Root, "push", "--quiet", "-u", "origin", "feature")

	// The same person's laptop pushes two commits to the branch; the desktop has an unpushed one on the same line.
	laptop := filepath.Join(filepath.Dir(p.Root), "laptop")
	run(t, filepath.Dir(p.Root), "clone", "--quiet", "-b", "feature", filepath.Join(filepath.Dir(p.Root), "remote.git"), laptop)
	identify(t, laptop)
	pushChange(t, laptop, "feature.txt", "laptop\n")
	pushChange(t, laptop, "laptop.txt", "laptop\n")
	write(t, p.Root, "feature.txt", "desktop\n")
	run(t, p.Root, "commit", "--quiet", "-am", "desktop work")
	pushChange(t, other, "theirs.txt", "theirs\n")

	published := run(t, laptop, "rev-parse", "HEAD")
	r := Sync(ctx, p)
	if !nudged(r, "Rebasing hit conflicts") || strings.Contains(strings.Join(r.Done, "\n"), "Pushed the rebased") {
		t.Fatalf("report = %+v", r)
	}
	if now := run(t, p.Root, "ls-remote", "origin", "refs/heads/feature"); !strings.HasPrefix(now, published) {
		t.Fatalf("origin/feature lost the laptop's commits: %s, was %s", now, published)
	}

	// A rebase left in progress is named as such, and nothing moves meanwhile.
	runErr(p.Root, "rebase", "origin/feature")
	r = Sync(ctx, p)
	if !nudged(r, "A rebase is in progress") || nudged(r, "HEAD is detached") || len(r.Done) > 0 {
		t.Fatalf("report during a rebase = %+v", r)
	}
}

func TestSyncNeitherRebasesNorPushesABranchCutFromAReleaseBranch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	other, p := clones(t)
	p.Config.Git.Staging, p.Config.Git.Production = "test", "main"
	run(t, other, "push", "--quiet", "origin", "dev:main")
	run(t, p.Root, "fetch", "--quiet")
	released := run(t, p.Root, "rev-parse", "origin/main")
	pushChange(t, other, "unreleased.txt", "unreleased\n")

	fix := func(branch, start string) Report {
		t.Helper()
		run(t, p.Root, "switch", "--quiet", "-c", branch, start)
		write(t, p.Root, branch+".txt", "fix\n")
		run(t, p.Root, "add", ".")
		run(t, p.Root, "commit", "--quiet", "-m", "fix on "+branch)
		r := Push(ctx, p, Sync(ctx, p))
		if len(r.Done) > 0 || !nudged(r, "which was cut from "+start+" rather than from dev") || nudged(r, "drifting") || nudged(r, "not pushed") {
			t.Fatalf("%s: report = %+v", branch, r)
		}
		if _, err := runErr(p.Root, "merge-base", "--is-ancestor", "origin/dev", "HEAD"); err == nil {
			t.Fatalf("%s was rebased onto unreleased development", branch)
		}
		return r
	}
	// Cut from the remote branch, it tracks production: nothing may be pushed there.
	if r := fix("hotfix", "origin/main"); !nudged(r, "git push -u origin hotfix") {
		t.Fatalf("report = %+v", r)
	}
	if now := run(t, p.Root, "ls-remote", "origin", "refs/heads/main"); !strings.HasPrefix(now, released) {
		t.Fatalf("production moved: %s", now)
	}
	// Cut from a local copy of production, it tracks nothing, and Git still records where it started.
	run(t, p.Root, "branch", "--quiet", "--no-track", "main", "origin/main")
	fix("hotfix2", "main")
}

func TestSyncPublishesAPushedFeatureBranchOnceItsConflictWasResolvedByHand(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	other, p := clones(t)
	run(t, p.Root, "switch", "--quiet", "-c", "feature")
	write(t, p.Root, "shared.txt", "mine\n")
	run(t, p.Root, "commit", "--quiet", "-am", "mine")
	run(t, p.Root, "push", "--quiet", "-u", "origin", "feature")
	pushChange(t, other, "shared.txt", "theirs\n")

	if r := Sync(ctx, p); !nudged(r, "would conflict in shared.txt") || !nudged(r, "Then run `mem sync`, which publishes the rebased branch") {
		t.Fatalf("report = %+v", r)
	}
	// The user resolves the rebase as the nudge says.
	runErr(p.Root, "rebase", "origin/dev")
	write(t, p.Root, "shared.txt", "both\n")
	run(t, p.Root, "add", ".")
	run(t, p.Root, "-c", "core.editor=true", "rebase", "--continue")
	resolved := run(t, p.Root, "rev-parse", "HEAD")

	r := Sync(ctx, p)
	if !strings.Contains(strings.Join(r.Done, "\n"), "Pushed the rebased feature to origin") || len(r.Nudges) > 1 {
		t.Fatalf("report = %+v", r)
	}
	if now := run(t, p.Root, "rev-parse", "HEAD"); now != resolved {
		t.Fatalf("sync changed the resolved branch: %s, was %s", now, resolved)
	}
	if now := run(t, p.Root, "ls-remote", "origin", "refs/heads/feature"); !strings.HasPrefix(now, resolved) {
		t.Fatalf("origin/feature is not the resolved branch: %s", now)
	}
	if _, err := runErr(p.Root, "config", "--get", leaseKey("feature")); err == nil {
		t.Fatal("the lease record outlived the push")
	}
}

func TestSyncLeavesAFeatureBranchThatWasMergedWithAMergeCommit(t *testing.T) {
	t.Parallel()
	other, p := clones(t)
	featureBranch(t, p.Root)
	run(t, p.Root, "push", "--quiet", "-u", "origin", "feature")
	pushed := run(t, p.Root, "rev-parse", "HEAD")
	// Merged on the Git host, as a pull request with a merge commit.
	run(t, other, "fetch", "--quiet")
	run(t, other, "merge", "--quiet", "--no-ff", "--no-edit", "origin/feature")
	run(t, other, "push", "--quiet")

	r := Sync(context.Background(), p)
	if len(r.Done) > 0 || !nudged(r, "every commit on it is already in origin/dev: it has been merged") || !nudged(r, "git branch -d feature") {
		t.Fatalf("report = %+v", r)
	}
	if now := run(t, p.Root, "ls-remote", "origin", "refs/heads/feature"); !strings.HasPrefix(now, pushed) {
		t.Fatalf("development's commits were pushed to the merged branch: %s", now)
	}
}

// Package converge keeps a checkout close to the shared codebase: it applies
// safe Git updates automatically and produces nudges for everything else.
package converge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/structure"
)

const (
	fetchTimeout = 20 * time.Second
	// pushAttempts bounds how often a push is retried after others pushed first.
	pushAttempts = 3
	largeFiles   = 15
	largeLines   = 800
)

type Report struct {
	Remote    string
	HasRemote bool
	Dev       string
	// Guarded marks a branch mem never commits to or pushes (project.GitConfig.Guarded); SingleBranch says
	// whether that is the base branch of a single-branch project rather than staging or production.
	Guarded      bool
	SingleBranch bool
	// Base marks the [git] base branch, which never follows development, guarded or not.
	Base     bool
	Branch   string
	Upstream string
	// Gone is the upstream the branch tracked, such as origin/dev, when that remote branch has been deleted.
	Gone        string
	Development string
	Fetched     bool
	FetchError  string
	// Dirty reports changes to tracked files, which keep a rebase from running; Untracked reports new files.
	Dirty       bool
	Untracked   bool
	Uncommitted structure.Drift
	Ahead       int
	Behind      int
	DevAhead    int
	DevBehind   int
	// Landed reports a branch whose changes are already in development although its commits are not, as after a
	// squash merge.
	Landed bool
	Done   []string
	Nudges []string
	// Before and After are the upstream's revisions before and after the fetch;
	// they differ when others pushed since this checkout last fetched.
	Before, After string
	// MainCheckout is the main working tree when this checkout is a linked worktree.
	MainCheckout string
	// Rewritten marks an upstream that was force-pushed on a branch mem never rewrites, which mem neither follows
	// nor pushes to until the user has settled it.
	Rewritten bool
	// From is the staging, production or base branch this branch was cut from (startedFrom), or "".
	From string
	// InProgress names a Git operation that was started and not finished ("rebase", "merge", "cherry-pick").
	InProgress string
	// devHandled records that followDevelopment already acted on or reported the branch's drift from development.
	devHandled bool
}

// Sync fetches, fast-forwards or rebases where that is safe, and reports what remains.
func Sync(ctx context.Context, p project.Project) Report {
	remote := p.Config.Git.Remote
	before := upstreamRevision(ctx, p)
	fetchCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	_, fetchErr := git.Run(fetchCtx, p.Root, "fetch", "--prune", "--quiet", remote)

	r := inspect(ctx, p)
	if fetchErr != nil {
		r.FetchError, _, _ = strings.Cut(fetchErr.Error(), "\n")
		if r.HasRemote {
			r.Nudges = append(r.Nudges, fmt.Sprintf("Could not fetch from %s, so the state below may be stale (%s). Tell the user, and run `mem sync` once the remote is reachable.", remote, r.FetchError))
		}
		r.Nudges = append(r.Nudges, standingNudges(r, "run `mem sync`")...)
		return r
	}
	r.Fetched = true
	r.Before, r.After = before, upstreamRevision(ctx, p)
	// A rewritten upstream can leave the branch only ahead, holding commits the rewrite dropped; catching up then
	// keeps a later push from restoring them.
	if r.InProgress != "" {
		// Nothing moves while a rebase or merge is under way.
		r.Nudges = append(r.Nudges, standingNudges(r, "")...)
		return r
	}
	resolved := rebasedByHand(ctx, p.Root, r)
	if !resolved && r.Branch != "" && r.Upstream != "" && (r.Behind > 0 || len(dropped(ctx, p.Root, r.Upstream)) > 0) {
		r = update(ctx, p, r)
	}
	if feature(r) && !r.Landed && !merged(r) && (r.DevBehind > 0 || resolved) {
		r = followDevelopment(ctx, p, r, resolved)
	}
	r.Nudges = append(r.Nudges, standingNudges(r, "")...)
	return r
}

// inProgress names the Git operation the checkout is in the middle of, or "".
func inProgress(ctx context.Context, root string) string {
	for _, state := range []struct{ file, name string }{{"rebase-merge", "rebase"}, {"rebase-apply", "rebase"}, {"MERGE_HEAD", "merge"}, {"CHERRY_PICK_HEAD", "cherry-pick"}} {
		path, err := git.Run(ctx, root, "rev-parse", "--path-format=absolute", "--git-path", state.file)
		if err != nil {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			return state.name
		}
	}
	return ""
}

// Local inspects cached refs without fetching or changing anything.
func Local(ctx context.Context, p project.Project) Report {
	r := inspect(ctx, p)
	r.Nudges = standingNudges(r, "run `mem sync`")
	return r
}

func update(ctx context.Context, p project.Project, r Report) Report {
	behind, ahead := r.Behind, r.Ahead
	lost := dropped(ctx, p.Root, r.Upstream)
	if len(lost) > 0 && !feature(r) {
		// Only a feature branch is ever rewritten, by its owner's mem. Anywhere else, following would silently drop
		// commits here too, and pushing would silently restore them: both are the user's call.
		head, _ := git.Run(ctx, p.Root, "rev-parse", "--short", "HEAD")
		r.Rewritten = true
		r.Nudges = append(r.Nudges, fmt.Sprintf("%s was rewritten (force-pushed): %d commit(s) this checkout got from it are no longer on it (%s). mem changed nothing and pushed nothing. Tell the user and settle it with them. To keep those commits: `git rebase %s` puts them on top of the new history, and `mem sync` pushes them again. To accept the rewrite: `git rebase --fork-point %s` drops them here too; they stay reachable as %s.", r.Upstream, len(lost), some(lost), r.Upstream, r.Upstream, head))
		return r
	}
	switch {
	case ahead == 0:
		if _, err := git.Run(ctx, p.Root, "merge", "--ff-only", "--quiet", r.Upstream); err != nil {
			r.Nudges = append(r.Nudges, fmt.Sprintf("%s is %d commit(s) behind %s but could not be fast-forwarded, most likely because uncommitted changes touch the same files. Tell the user; commit the work in progress, then run `mem sync`.", r.Branch, behind, r.Upstream))
			return r
		}
		r.Done = append(r.Done, fmt.Sprintf("Fast-forwarded %s by %d commit(s) from %s.", r.Branch, behind, r.Upstream))
	case r.Dirty:
		r.Nudges = append(r.Nudges, fmt.Sprintf("%s has diverged from %s (%d local, %d incoming commit(s)) and uncommitted changes prevent rebasing. Tell the user; commit the work in progress, then run `mem sync`.", r.Branch, r.Upstream, ahead, behind))
		return r
	case hasMerges(ctx, p.Root, r.Upstream+"..HEAD"):
		r.Nudges = append(r.Nudges, fmt.Sprintf("%s has diverged from %s (%d local, %d incoming commit(s)), and the local commits include a merge that rebasing would flatten into copies, so mem left them unchanged. Tell the user; bring the incoming commits in with a merge (`git merge --no-ff %s`), then push with `mem sync`.", r.Branch, r.Upstream, ahead, behind, r.Upstream))
		return r
	default:
		args := []string{"rebase", "--quiet", r.Upstream}
		was, _ := git.Run(ctx, p.Root, "rev-parse", "--short", "HEAD")
		if len(lost) > 0 {
			// Replay only the commits made here since the old upstream, not the old upstream's own commits.
			args = []string{"rebase", "--quiet", "--fork-point", r.Upstream}
		}
		if _, err := git.Run(ctx, p.Root, args...); err != nil {
			git.Run(ctx, p.Root, "rebase", "--abort")
			r.Nudges = append(r.Nudges, fmt.Sprintf("%s has diverged from %s (%d local, %d incoming commit(s)). Rebasing hit conflicts, so it was aborted and nothing changed. Tell the user and resolve it together: `git rebase %s`, fix the conflicts, `git rebase --continue`.", r.Branch, r.Upstream, ahead, behind, r.Upstream))
			return r
		}
		if len(lost) > 0 {
			r.Done = append(r.Done, fmt.Sprintf("Caught up with %s, which was rewritten (rebased and force-pushed from another checkout): the commits made here are now on top of it, and %d commit(s) it no longer holds were left out (%s). The branch as it was stays reachable as %s.", r.Upstream, len(lost), some(lost), was))
		} else {
			r.Done = append(r.Done, fmt.Sprintf("Rebased %d local commit(s) onto %s, which had %d new commit(s).", ahead, r.Upstream, behind))
		}
	}
	updated := inspect(ctx, p)
	updated.Fetched, updated.Done, updated.Nudges, updated.Before, updated.After = r.Fetched, r.Done, r.Nudges, r.Before, r.After
	return updated
}

func standingNudges(r Report, behindAction string) []string {
	var nudges []string
	dev := r.Dev
	if n := len(r.Uncommitted.Changes); n > largeFiles || r.Uncommitted.Lines > largeLines {
		nudges = append(nudges, fmt.Sprintf("Uncommitted changes span %d code file(s) and %d line(s). Commit the finished, coherent parts before continuing, so each commit stays reviewable.", n, r.Uncommitted.Lines))
	}
	switch {
	case r.InProgress == "rebase":
		// A rebase detaches HEAD until it ends, and switching branches now would strand it.
		return append(nudges, "A rebase is in progress. Finish it before anything else: fix the conflicts, `git add` the files and `git rebase --continue`, or give it up with `git rebase --abort`. Then run `mem sync`.")
	case r.InProgress != "":
		nudges = append(nudges, fmt.Sprintf("A %s is in progress. Finish it before anything else: fix the conflicts and commit, or give it up with `git %s --abort`. Then run `mem sync`.", r.InProgress, r.InProgress))
	}
	switch {
	case r.Branch == "":
		return append(nudges, "HEAD is detached. Tell the user, and switch to a branch before making changes.")
	case !r.HasRemote:
		return append(nudges, fmt.Sprintf("This repository has no remote named %s, so nobody else can see its work. Tell the user; add the shared remote (`git remote add %s <url>`) or set the remote in .mem/config.toml.", r.Remote, r.Remote))
	case r.Gone != "" && r.Landed:
		// The landed nudge below says what to do with the branch; `git branch -d` would refuse it.
	case r.Gone != "" && r.Branch == dev:
		nudges = append(nudges, fmt.Sprintf("%s tracked %s, which has been deleted from %s. Tell the user, and do not publish %s again unless they ask: the shared codebase may have moved to another branch.", dev, r.Gone, r.Remote, dev))
	case r.Gone != "":
		nudges = append(nudges, fmt.Sprintf("%s tracked %s, which has been deleted from %s, often once it was merged. Tell the user; if its work is in %s, switch there (`git switch %s`) and delete it (`git branch -d %s`), and otherwise ask them before publishing it again.", r.Branch, r.Gone, r.Remote, dev, dev, r.Branch))
	case r.Upstream == "" && r.Branch == dev:
		nudges = append(nudges, fmt.Sprintf("%s is not on %s yet, so nobody else can see its commits. Tell the user, and publish it with `git push -u %s %s`.", dev, r.Remote, r.Remote, dev))
	case r.Upstream == "":
		nudges = append(nudges, fmt.Sprintf("%s has no remote counterpart, so nobody else can see its commits. Tell the user; publish it (`git push -u %s %s`) or integrate it into %s.", r.Branch, r.Remote, r.Branch, dev))
	case behindAction != "" && r.Behind > 0:
		nudges = append(nudges, fmt.Sprintf("%s is %d commit(s) behind %s (as of the last fetch). %s to update it before continuing.", r.Branch, r.Behind, r.Upstream, capitalize(behindAction)))
	case behindAction == "" && Unpushed(r) != "":
		nudges = append(nudges, Unpushed(r))
	}
	if r.Guarded && !r.SingleBranch {
		return append(nudges, fmt.Sprintf("You are on %s, which only moves by `mem promote`. Tell the user, and switch to %s (`git switch %s`) before making changes.", r.Branch, dev, dev))
	}
	if r.Base {
		return append(nudges, fmt.Sprintf("You are on %s, the base branch, which only takes in released code and is never committed to. Tell the user, and switch to %s (`git switch %s`) before making changes.", r.Branch, dev, dev))
	}
	if r.From != "" {
		return append(nudges, fmt.Sprintf("You are on %s, which was cut from %s rather than from %s, so mem leaves it as it is and does not rebase it onto %s. Tell the user; its work reaches the shared codebase only once it is merged into %s.", r.Branch, r.From, dev, dev, dev))
	}
	if r.Branch != dev && r.Landed {
		nudges = append(nudges, landedNudge(r))
	} else if merged(r) {
		nudges = append(nudges, fmt.Sprintf("You are on %s, and every commit on it is already in %s: it has been merged. Tell the user; unless they still want it, switch to %s (`git switch %s`) and delete it (`git branch -d %s`). Its copy on %s remains; ask them before deleting it (`git push %s --delete %s`).", r.Branch, r.Development, dev, dev, r.Branch, r.Remote, r.Remote, r.Branch))
	} else if r.Branch != dev && r.DevBehind > 0 && !r.devHandled {
		nudges = append(nudges, fmt.Sprintf("You are on %s, not the development branch %s, and it is %d commit(s) behind %s. Tell the user this branch is drifting from the shared codebase; bring %s into it soon and merge it back into %s as early as possible.", r.Branch, dev, r.DevBehind, r.Development, r.Development, dev))
	} else if r.Branch != dev && r.DevAhead > 0 {
		line := fmt.Sprintf("You are on %s, which has %d commit(s) not yet in %s. Tell the user; merge it into %s soon so everyone works on the same code.", r.Branch, r.DevAhead, dev, dev)
		if r.DevBehind == 0 {
			line += fmt.Sprintf(" It contains all of %s, so with their agreement merge it as a fast-forward: %s.", r.Development, MergeBack(r.Remote, dev, r.Branch, r.Upstream != ""))
		}
		nudges = append(nudges, line)
	}
	return nudges
}

// Push pushes the branch after a catch-up that left it ahead of its upstream and not behind, and reports the
// outcome in place of the unpushed nudge. When others pushed in the meantime, it catches up and tries again, a few
// times at most. Staging and production only move through promotion, and a single-branch project's base only takes
// in released code, so guarded branches are never pushed.
func Push(ctx context.Context, p project.Project, r Report) Report {
	if !r.Fetched || r.Upstream == "" || r.Ahead == 0 || r.Behind > 0 || r.Guarded || r.Rewritten {
		return r
	}
	stale := Unpushed(r)
	nudges := r.Nudges[:0:0]
	for _, line := range r.Nudges {
		if line != stale {
			nudges = append(nudges, line)
		}
	}
	for attempt := 1; ; attempt++ {
		err := git.Push(ctx, p.Root, r.Remote, r.Branch)
		if err == nil {
			if attempt > 1 {
				r.Done = append(r.Done, fmt.Sprintf("%s moved on during the push, so mem caught up and pushed again.", r.Upstream))
			}
			r.Done = append(r.Done, fmt.Sprintf("Pushed %d commit(s) to %s.", r.Ahead, r.Upstream))
			r.Ahead = 0
			break
		}
		if errors.Is(err, git.ErrRemoteAhead) && attempt < pushAttempts {
			caught, ok := catchUp(ctx, p, r)
			if ok {
				r = caught
				continue
			}
			if len(caught.Nudges) > 0 {
				caught.Nudges = append(nudges, caught.Nudges...)
				return caught
			}
		}
		nudges = append(nudges, fmt.Sprintf("Pushing %s failed (%v). Tell the user; teammates will not see these commits until a `mem sync` pushes them.", r.Branch, err))
		break
	}
	r.Nudges = nudges
	return r
}

// catchUp brings in commits others pushed while this checkout was pushing, so the push can be tried again. It
// reports false when the push should not be retried: the fetch failed, or catching up left a nudge.
func catchUp(ctx context.Context, p project.Project, r Report) (Report, bool) {
	fetchCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	if _, err := git.Run(fetchCtx, p.Root, "fetch", "--quiet", r.Remote); err != nil {
		return r, false
	}
	fresh := inspect(ctx, p)
	fresh.Fetched, fresh.Done, fresh.Before, fresh.After = true, r.Done, r.Before, r.After
	fresh = update(ctx, p, fresh)
	return fresh, len(fresh.Nudges) == 0 && fresh.Behind == 0 && fresh.Ahead > 0
}

// Unpushed describes local commits that are not on the upstream yet. Checks that
// do not fetch leave it out: `mem sync` and record completion push after a fetch.
func Unpushed(r Report) string {
	if r.Upstream == "" || r.Ahead == 0 || r.Behind > 0 || r.Rewritten {
		return ""
	}
	return fmt.Sprintf("%d local commit(s) on %s are not pushed to %s. Tell the user, and push them at the next sensible point (`mem sync`) so everyone works on the same code.", r.Ahead, r.Branch, r.Upstream)
}

// Worktree is the nudge for working in a linked worktree, or "" in the main checkout.
func Worktree(r Report) string {
	if r.MainCheckout == "" {
		return ""
	}
	branch := ""
	if r.Branch != "" && r.Branch != r.Dev {
		branch = fmt.Sprintf(" Its work sits on %s and reaches everyone only once that is merged into %s.", r.Branch, r.Dev)
	}
	if r.Branch != r.Dev {
		// Git checks a branch out in one worktree only, so the `git switch` that other nudges give fails here.
		branch += fmt.Sprintf(" While the main checkout has %s checked out, `git switch %s` fails here: do steps on %s in the main checkout.", r.Dev, r.Dev, r.Dev)
	}
	return fmt.Sprintf("This checkout is a Git worktree; the main checkout is %s. mem works toward one shared checkout on %s.%s Tell the user they are working in a worktree. If they intended it, carry on; if not, they should continue in the main checkout and turn off worktree sessions for this project in their coding agent.", r.MainCheckout, r.Dev, branch)
}

func inspect(ctx context.Context, p project.Project) Report {
	g := p.Config.Git
	remote, dev := g.Remote, g.Development
	r := Report{Remote: remote, Dev: dev, SingleBranch: g.SingleBranch, Branch: git.CurrentBranch(ctx, p.Root), Development: remote + "/" + dev}
	r.Guarded = g.Guarded(r.Branch)
	r.Base = r.Branch != "" && r.Branch == g.Base
	status, _ := git.Run(ctx, p.Root, "status", "--porcelain")
	for _, line := range strings.Split(status, "\n") {
		switch {
		case strings.HasPrefix(line, "?? "):
			r.Untracked = true
		case line != "":
			r.Dirty = true
		}
	}
	r.Uncommitted, _ = structure.ChangesSince(ctx, p, "HEAD")
	_, err := git.Run(ctx, p.Root, "remote", "get-url", remote)
	r.HasRemote = err == nil
	r.MainCheckout = git.MainCheckout(ctx, p.Root)
	r.InProgress = inProgress(ctx, p.Root)
	if r.Branch == "" {
		return r
	}
	if r.Branch != dev && !r.Guarded && !r.Base {
		r.From = startedFrom(ctx, p, r.Branch)
	}
	r.Upstream = upstream(ctx, p, r.Branch)
	if r.Upstream != "" {
		r.Ahead, r.Behind = counts(ctx, p.Root, r.Upstream)
	} else {
		r.Gone = goneUpstream(ctx, p.Root, r.Branch)
	}
	if r.Branch != dev && refExists(ctx, p.Root, "refs/remotes/"+r.Development) {
		r.DevAhead, r.DevBehind = counts(ctx, p.Root, r.Development)
		r.Landed = r.DevAhead > 0 && !r.Guarded && !r.Base && landed(ctx, p.Root, r.Development)
	}
	return r
}

// upstream names the branch's remote counterpart: the branch of the same name on the project's remote, or "". The
// upstream Git is configured to track does not count when it is another branch: `git switch -c feature origin/dev`
// makes feature track development, and comparing with it or pushing to it would put the branch's commits there.
func upstream(ctx context.Context, p project.Project, branch string) string {
	if name := p.Config.Git.Remote + "/" + branch; refExists(ctx, p.Root, "refs/remotes/"+name) {
		return name
	}
	return ""
}

// goneUpstream names the upstream a branch is configured to track when that remote branch no longer exists, or "".
func goneUpstream(ctx context.Context, root, branch string) string {
	out, err := git.Run(ctx, root, "for-each-ref", "--format=%(upstream:short) %(upstream:track)", "refs/heads/"+branch)
	if name, track, _ := strings.Cut(out, " "); err == nil && track == "[gone]" {
		return name
	}
	return ""
}

// upstreamRevision is the commit the current branch's upstream points at, or "" when there is none.
func upstreamRevision(ctx context.Context, p project.Project) string {
	branch := git.CurrentBranch(ctx, p.Root)
	if branch == "" {
		return ""
	}
	name := upstream(ctx, p, branch)
	if name == "" {
		return ""
	}
	rev, _ := git.Run(ctx, p.Root, "rev-parse", "--verify", "--quiet", name)
	return rev
}

func counts(ctx context.Context, root, ref string) (ahead, behind int) {
	out, err := git.Run(ctx, root, "rev-list", "--left-right", "--count", "HEAD..."+ref)
	if err != nil {
		return 0, 0
	}
	fields := strings.Fields(out)
	if len(fields) == 2 {
		ahead, _ = strconv.Atoi(fields[0])
		behind, _ = strconv.Atoi(fields[1])
	}
	return ahead, behind
}

func refExists(ctx context.Context, root, ref string) bool {
	_, err := git.Run(ctx, root, "rev-parse", "--verify", "--quiet", ref)
	return err == nil
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

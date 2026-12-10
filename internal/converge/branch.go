package converge

import (
	"context"
	"fmt"
	"strings"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
)

// feature reports whether r is on a branch that follows development: a named branch other than development, the
// guarded branches and the base branch, that was not cut from one of those, with the remote development branch known.
func feature(r Report) bool {
	return r.Branch != "" && r.Branch != r.Dev && !r.Guarded && !r.Base && r.From == "" && r.HasRemote
}

// merged reports a published feature branch with no commit that development lacks while development has moved on:
// it was merged there, by a merge commit or a fast-forward. Rebasing it would only move it along development and
// push development's commits to its remote copy.
func merged(r Report) bool {
	return feature(r) && r.Upstream != "" && r.DevAhead == 0 && r.DevBehind > 0
}

// startedFrom names the staging, production or base branch that branch was cut from, or "". Such a branch, a
// hotfix on production for one, holds released code and must not be rebased onto unreleased development. Commits
// cannot tell: production is part of development's history, so a branch cut from production looks like one cut
// from development at the last release. Git records the difference in two places: the upstream the branch was set
// to track (`git switch -c hotfix origin/main`), and the first line of its reflog (`git switch -c hotfix main`).
func startedFrom(ctx context.Context, p project.Project, branch string) string {
	g := p.Config.Git
	released := func(name string) bool {
		return name != "" && name != g.Development && (name == g.Staging || name == g.Production || name == g.Base)
	}
	tracked, _ := git.Run(ctx, p.Root, "config", "--get", "branch."+branch+".merge")
	if name := strings.TrimPrefix(tracked, "refs/heads/"); released(name) {
		return g.Remote + "/" + name
	}
	created, _ := git.Run(ctx, p.Root, "reflog", "show", "--format=%gs", "refs/heads/"+branch)
	if i := strings.LastIndex(created, "\n"); i >= 0 {
		created = created[i+1:]
	}
	if origin, ok := strings.CutPrefix(created, "branch: Created from "); ok && released(strings.TrimPrefix(strings.TrimPrefix(origin, "refs/heads/"), g.Remote+"/")) {
		return origin
	}
	return ""
}

// followDevelopment rebases a feature branch onto a development branch that has moved on, so the branch never
// drifts far and merging it back is a fast-forward. A branch already pushed is force-pushed with a lease, but only
// when every commit on its remote copy outside development is the user's; a branch others commit to is never
// rewritten. A rebase that would conflict is aborted and reported, leaving the branch as it was. resolved says the
// user has since done that rebase by hand (rebasedByHand), which leaves only the push.
func followDevelopment(ctx context.Context, p project.Project, r Report, resolved bool) Report {
	r.devHandled = true
	behind := r.DevBehind
	if r.Upstream != "" && r.Behind > 0 && !resolved {
		// The branch still lacks commits of its own remote copy, pushed from another machine and not brought in
		// (a conflict, or a file in the way), which the nudge above reports. Rebasing and force-pushing now would
		// delete them from the remote: the lease only proves nobody pushed since the fetch.
		return r
	}
	if behind > 0 && r.Dirty {
		r.Nudges = append(r.Nudges, fmt.Sprintf("%s is %d commit(s) behind %s, and uncommitted changes prevent rebasing it. Commit the work in progress, then run `mem sync` to bring %s in.", r.Branch, behind, r.Development, r.Dev))
		return r
	}
	published := r.Upstream != "" && countRange(ctx, p.Root, r.Development+".."+r.Upstream) > 0
	if published {
		if others := otherAuthors(ctx, p.Root, r.Development+".."+r.Upstream); len(others) > 0 {
			r.Nudges = append(r.Nudges, fmt.Sprintf("%s is %d commit(s) behind %s, but %s also has commits by %s, so mem does not rewrite it. Tell the user; bring %s in with them (`git merge %s` keeps everyone's history intact).", r.Branch, behind, r.Development, r.Branch, strings.Join(others, ", "), r.Dev, r.Development))
			return r
		}
	}
	if hasMerges(ctx, p.Root, r.Development+"..HEAD") {
		r.Nudges = append(r.Nudges, fmt.Sprintf("%s is %d commit(s) behind %s, and its commits include a merge that rebasing would flatten into copies, so mem left it unchanged. Tell the user; bring %s in with a merge (`git merge --no-ff %s`).", r.Branch, behind, r.Development, r.Dev, r.Development))
		return r
	}
	lease, _ := git.Run(ctx, p.Root, "rev-parse", "--verify", "--quiet", r.Upstream)
	if behind > 0 {
		if _, err := git.Run(ctx, p.Root, "rebase", "--quiet", r.Development); err != nil {
			conflicts, _ := git.Run(ctx, p.Root, "diff", "--name-only", "--diff-filter=U")
			git.Run(ctx, p.Root, "rebase", "--abort")
			files := strings.Join(strings.Fields(conflicts), ", ")
			if files == "" {
				files = "files Git did not name"
			}
			line := fmt.Sprintf("%s is %d commit(s) behind %s, and rebasing it would conflict in %s, so mem left it unchanged. Tell the user; resolve it while the conflict is small: `git rebase %s`, fix the conflicts, `git rebase --continue`.", r.Branch, behind, r.Development, files, r.Development)
			if published {
				// The rebased branch can then only be published by replacing its remote copy. mem does that at the
				// next sync, provided the remote copy is still the one whose commits were just found to be the user's.
				git.Run(ctx, p.Root, "config", leaseKey(r.Branch), lease)
				line += fmt.Sprintf(" Then run `mem sync`, which publishes the rebased branch in place of its copy on %s; do not push it yourself.", r.Remote)
			}
			r.Nudges = append(r.Nudges, line)
			return r
		}
		r.Done = append(r.Done, fmt.Sprintf("Rebased %s onto %s (%d new commit(s)). Run the tests before continuing: code can break without a Git conflict.", r.Branch, r.Development, behind))
	}
	if published {
		if _, err := git.Run(ctx, p.Root, "push", "--quiet", "--force-with-lease=refs/heads/"+r.Branch+":"+lease, r.Remote, "HEAD:refs/heads/"+r.Branch); err != nil {
			r.Nudges = append(r.Nudges, fmt.Sprintf("Pushing the rebased %s was refused (%s): someone pushed to it in the meantime, so nothing was overwritten. Tell the user; run `mem sync` to bring their commits in.", r.Branch, firstLine(err.Error())))
		} else {
			git.Run(ctx, p.Root, "config", "--unset", leaseKey(r.Branch))
			r.Done = append(r.Done, fmt.Sprintf("Pushed the rebased %s to %s (with a lease, so nothing unseen was overwritten).", r.Branch, r.Remote))
		}
	}
	updated := inspect(ctx, p)
	updated.Fetched, updated.Done, updated.Nudges, updated.Before, updated.After, updated.devHandled = r.Fetched, r.Done, r.Nudges, r.Before, r.After, true
	return updated
}

// leaseKey is where mem keeps, in the repository's own Git config, the commit a published feature branch's remote
// copy was at when mem asked for its rebase onto development to be resolved by hand.
func leaseKey(branch string) string { return "branch." + branch + ".mem-rebase-lease" }

// rebasedByHand reports a published feature branch whose rebase onto development conflicted, was resolved by hand
// as mem asked, and now differs from its remote copy only for that reason: the remote copy is still at the commit
// recorded then, and the branch sits on development commits that copy lacks. Publishing it means replacing the
// remote copy, which mem does here rather than rebasing the branch back onto its old self.
func rebasedByHand(ctx context.Context, root string, r Report) bool {
	if !feature(r) || r.Upstream == "" || r.Ahead == 0 || r.Behind == 0 || r.Dirty {
		return false
	}
	lease, err := git.Run(ctx, root, "config", "--get", leaseKey(r.Branch))
	if err != nil || lease == "" {
		return false
	}
	if at, _ := git.Run(ctx, root, "rev-parse", "--verify", "--quiet", r.Upstream); at != lease {
		// The remote copy has moved since: the record no longer says anything about it.
		git.Run(ctx, root, "config", "--unset", leaseKey(r.Branch))
		return false
	}
	base, err := git.Run(ctx, root, "merge-base", "HEAD", r.Development)
	if err != nil {
		return false
	}
	_, onCopy := git.Run(ctx, root, "merge-base", "--is-ancestor", base, r.Upstream)
	return onCopy != nil
}

// dropped lists the commits of the current branch that its upstream once held and holds no longer, newest first
// as "hash subject": the upstream was rewritten, as when a teammate's or another checkout's mem rebased and
// force-pushed the branch. Git's reflog of the remote branch remembers what it held, so this stays known after the
// fetch that brought the rewrite, however often mem runs before it is settled.
func dropped(ctx context.Context, root, upstream string) []string {
	fork, err := git.Run(ctx, root, "merge-base", "--fork-point", upstream, "HEAD")
	if err != nil || fork == "" {
		return nil
	}
	base, err := git.Run(ctx, root, "merge-base", upstream, "HEAD")
	if err != nil || base == fork {
		return nil
	}
	out, err := git.Run(ctx, root, "log", "--format=%h %s", base+".."+fork)
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// some joins the first few of items, counting the rest.
func some(items []string) string {
	if len(items) > 3 {
		return strings.Join(items[:3], "; ") + fmt.Sprintf("; and %d more", len(items)-3)
	}
	return strings.Join(items, "; ")
}

// otherAuthors lists the author emails in rangeSpec other than the configured user's.
func otherAuthors(ctx context.Context, root, rangeSpec string) []string {
	email := git.UserEmail(ctx, root)
	out, err := git.Run(ctx, root, "log", "--format=%ae", rangeSpec)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var others []string
	for _, author := range strings.Fields(out) {
		if !strings.EqualFold(author, email) && !seen[author] {
			seen[author] = true
			others = append(others, author)
		}
	}
	return others
}

func countRange(ctx context.Context, root, rangeSpec string) int {
	out, err := git.Run(ctx, root, "rev-list", "--count", rangeSpec)
	if err != nil {
		return 0
	}
	var n int
	fmt.Sscanf(out, "%d", &n)
	return n
}

// hasMerges reports whether rangeSpec holds a merge commit, which a rebase would flatten.
func hasMerges(ctx context.Context, root, rangeSpec string) bool {
	out, _ := git.Run(ctx, root, "rev-list", "--merges", "--max-count=1", rangeSpec)
	return out != ""
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// Unsettled lists why the branch is not known to be in step with the shared codebase: the fetch failed, commits
// from its upstream are still to be brought in (a conflicting rebase or uncommitted changes stopped it), or, on a
// feature branch, development has not been taken in. Work that is declared finished, such as a completed spec,
// needs none of these. A repository without the remote has nothing to be out of step with.
func (r Report) Unsettled() []string {
	if !r.HasRemote {
		return nil
	}
	if !r.Fetched {
		return []string{fmt.Sprintf("could not fetch from %s (%s), so mem cannot confirm the branch is in step", r.Remote, r.FetchError)}
	}
	var reasons []string
	if r.Behind > 0 {
		reasons = append(reasons, fmt.Sprintf("%s is still %d commit(s) behind %s", r.Branch, r.Behind, r.Upstream))
	}
	if feature(r) && r.DevBehind > 0 {
		reasons = append(reasons, fmt.Sprintf("%s does not contain %d commit(s) from %s yet", r.Branch, r.DevBehind, r.Development))
	}
	return reasons
}

// landed reports whether merging HEAD into development would change nothing: the branch's changes are already
// there, as after a squash merge, which Git does not count as merging the branch's commits. It reports false when
// the merge would conflict, such as when development changed the same lines again since, and on a Git older than
// 2.38, which lacks `merge-tree --write-tree`.
func landed(ctx context.Context, root, development string) bool {
	merged, err := git.Run(ctx, root, "merge-tree", "--write-tree", development, "HEAD")
	if err != nil {
		return false
	}
	tree, err := git.Run(ctx, root, "rev-parse", development+"^{tree}")
	return err == nil && firstLine(merged) == tree
}

// landedNudge tells the user that the branch's work is already in development, so it can be deleted rather than
// rebased or merged.
func landedNudge(r Report) string {
	line := fmt.Sprintf("You are on %s, whose changes are already in %s although its %d commit(s) are not, as after a squash merge. Tell the user; unless they still want it, switch to %s (`git switch %s`) and delete it (`git branch -D %s`: Git does not count a squash merge as merged, so `-d` refuses).", r.Branch, r.Development, r.DevAhead, r.Dev, r.Dev, r.Branch)
	if r.Upstream != "" {
		line += fmt.Sprintf(" Its copy on %s remains; ask them before deleting it (`git push %s --delete %s`).", r.Remote, r.Remote, r.Branch)
	}
	return line
}

// MergeBack lists the commands that merge a branch containing all of development back into it as a fast-forward,
// push development through mem and delete the branch. published says whether the branch has a copy on the remote.
func MergeBack(remote, dev, branch string, published bool) string {
	steps := fmt.Sprintf("`git switch %s`, `mem sync`, `git merge --ff-only %s`, `mem sync` (which pushes %s), then delete the branch (`git branch -d %s`)", dev, branch, dev, branch)
	if !published {
		return steps
	}
	return steps + fmt.Sprintf(" and its copy on %s (`git push %s --delete %s`). If the branch has a pull request, merge that instead", remote, remote, branch)
}

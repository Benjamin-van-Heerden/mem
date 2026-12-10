---
created_at: "2026-12-10T17:34:10+02:00"
user: benjamin_van_heerden
commits: [9185f4e]
---

# Work Log - Sync fixes from the December review

## Goal

Fix the open sync findings of `docs/review-2026-12-10.md` (C2 to C5, C7, C8, C11, C12).

## What Was Accomplished

- **Push destination (C5).** `git.Push(ctx, root, remote, branch)` pushes `refs/heads/<branch>:refs/heads/<branch>`; `git.CommitPaths` takes the remote and pushes when `refs/remotes/<remote>/<branch>` exists. `converge.upstream` is the same-named remote branch or nothing: Git's configured upstream no longer counts when it is another branch.
- **Rewritten upstreams (C2, C3).** `dropped` compares `git merge-base --fork-point <upstream> HEAD` with the plain merge base: the commits between are what the upstream once held and dropped. It replaces the old test on this run's fetch, so the state is known in every run. `update` follows only on a feature branch, and names what was left out and the commit the branch was at; elsewhere it sets `Report.Rewritten`, which stops `Push` and the unpushed nudge, and gives both ways out.
- **Hand-resolved rebase (C4).** When rebasing a published feature branch onto development conflicts, `followDevelopment` records the remote copy's commit under `branch.<name>.mem-rebase-lease` in the repository's Git config and the nudge ends with `mem sync`. `rebasedByHand` recognises the result (diverged from the remote copy, the copy still at the recorded commit, the branch based on development commits the copy lacks) and `Sync` force-pushes with that lease instead of calling `update`.
- **Merged branches (C8).** `merged`: a published feature branch with `DevAhead == 0` and `DevBehind > 0` is neither rebased nor pushed and gets a nudge to delete it.
- **Commits on release branches (C7).** `commitBranch` (wrapping `hooks.PreCommit`) runs at the start of `task complete`, `task drop`, `spec start`, `spec complete` and `log commit`; `publish` returns a ⚠️ line instead of committing.
- **One-branch clones and worktrees (C11).** `leaveGuardedBranch` adds the development branch to the remote's fetch set and fetches it, or prints the commands when offline or when that fails. The worktree nudge says that `git switch <development>` fails there.
- **Timeouts (C12).** `RunEnv` sets `cmd.WaitDelay` so mem returns when its context ends although a hook keeps the pipes open, and treats `exec.ErrWaitDelay` as success, since Git itself succeeded then. The timeout message names pre-push hooks.

## Decisions

- A rewritten development branch is never followed automatically. Following drops the user's commits and pushing restores what a teammate removed; both are the user's call, so mem stops and lists the commits.
- No rescue refs: the done line and the nudge name the commit the branch was at, which Git's reflog keeps for 90 days.
- The lease for a hand-resolved rebase lives in the repository's Git config rather than under `.mem/local/`: it is per branch, local to the checkout, and goes away with the branch.
- `merged` applies to published branches only. An unpublished branch without commits of its own may be one that work is about to start on, and fast-forwarding it is harmless.
- The push time limits (30 seconds in sync, 60 in a promotion) are unchanged; the remaining-findings todo records that a slower pre-push hook still blocks pushes.

## Key Files Affected

- `internal/converge/converge.go`, `internal/converge/branch.go`, and their tests
- `internal/git/git.go`, `internal/git/git_test.go`
- `internal/cli/root.go`, `internal/cli/task.go`, `internal/cli/spec.go`, `internal/cli/log.go`, `internal/cli/onboard_branch.go`, `internal/cli/onboard.go`, `internal/cli/init.go`, with `task_test.go` and `onboard_branch_test.go`
- `internal/agentsmd/readme.md`, `docs/design.md`, `docs/status.md`, `.mem/structure.md`

## Notes

- A local remote ignores `--depth`; the shallow-clone test clones from a `file://` URL.
- `tracksRelease`, added earlier the same day, was removed again: with the upstream restricted to the same-named branch, a branch can no longer have staging or production as its upstream.

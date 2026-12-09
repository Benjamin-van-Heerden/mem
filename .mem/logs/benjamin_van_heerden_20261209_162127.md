---
created_at: "2026-12-09T16:21:27+02:00"
user: benjamin_van_heerden
commits: [bc35a29, 84d3f4d, 0dcecec, 92b2cee]
---

# Work Log - Feature branches: squash merges and the merge-back nudge

## Goal

Review how mem handles feature branches. Then fix what a squash merge broke, and make merging a branch back into development concrete.

## What Was Accomplished

### Ignore rules that hide records (bc35a29, from an earlier session today)

A `.gitignore` rule meant for something else, such as a Node project's bare `logs`, also matches `.mem/logs/`. The records there then never show in `git status`. `ignoredRecords` in `internal/cli/ignored_records.go` probes each place mem commits under `.mem/` with `git check-ignore`. `init`, `import agent-core` and every onboard print a ⚠️ line naming the rule, until it no longer matches.

### Guide fix (84d3f4d)

The Dev servers section of `internal/agentsmd/readme.md` repeated a clause ("who started it (… and who started it (…"). It now reads once. This repository's `.mem/README.md` picks the fix up at the first onboard after a release.

### Squash-merged feature branches (0dcecec)

Reproduced with `dist/mem-dev` in a scratch single-branch project: a feature branch with three commits, two on the same line, squash-merged into `dev` elsewhere. `mem sync` on the branch then had three problems:

- It said rebasing would conflict and asked to resolve it, although the work was already in `dev`.
- It nudged that the branch's 3 commits were not yet in `dev`, on every sync.
- Once the remote branch was deleted, it suggested `git branch -d`, which refuses a squash-merged branch.

The fix in `internal/converge`:

- `landed()` (in `branch.go`) runs `git merge-tree --write-tree <development> HEAD`. It compares the result with `<development>^{tree}`: if merging would change nothing, the branch's changes have landed.
- `inspect` sets `Report.Landed` for a branch with commits outside development that is not guarded and not the base.
- `Sync` skips `followDevelopment` for a landed branch.
- `standingNudges` prints `landedNudge` in place of the drift and ahead nudges. It suggests switching to development and `git branch -D`, and asks the user before `git push <remote> --delete <branch>` when the branch has a remote copy. The gone-upstream nudge with `-d` is left out for a landed branch.
- A merge that would conflict reports not landed. That happens when development changed the same lines again since, or on Git older than 2.38. Behaviour then falls back to the earlier rows.

`TestSyncRecognisesASquashMergedFeatureBranchInsteadOfRebasingIt` covers the case with the remote branch kept and then deleted. It fails without `landed`.

### Merge-back nudge and spec completion (92b2cee)

`converge.MergeBack(remote, dev, branch, published)` lists the fast-forward merge:

```
`git switch dev`, `mem sync`, `git merge --ff-only <branch>`, `mem sync` (which pushes dev), then delete the branch (`git branch -d <branch>`)
```

For a published branch it adds ` and its copy on origin (`git push origin --delete <branch>`). If the branch has a pull request, merge that instead`.

- The "N commit(s) not yet in dev" nudge appends it when the branch contains all of `origin/<development>` (`DevBehind == 0`). After a conflicting or refused rebase it keeps the plain text, since a fast-forward would be refused.
- Spec completion on a feature branch uses the same steps. It pushes through `mem sync` instead of `git push`, and also deletes the branch. Whether the branch is published comes from `refExists` on the remote ref.

Verified by following the nudge in a scratch repository with `dist/mem-dev`. mem rebased the published branch onto a moved `dev` and force-pushed it. The listed commands then fast-forwarded `dev`, pushed it and deleted both copies of the branch.

The guide's Branches and releases section, the design table in `docs/design.md` and `docs/status.md` describe both changes.

## Decisions

- **No merge command; a concrete nudge instead** (the user, on Claude's recommendation). The branch is kept rebased, so merging back is a fast-forward of a few ordinary Git commands. The cases that need judgment (conflicts, others' commits, merges) would be refused by a command too. Teams often merge through pull requests, and the design keeps mem from adding its own workflow on top of Git. Revisit only if agents keep getting the steps wrong despite the nudge.
- **Merge-back pushes through `mem sync`**, matching the ground rule that pushes go through mem.
- **Detection is by content, not history.** `merge-tree` compares trees, so it catches squash merges that ancestry checks cannot. It accepts missing the case where development changed the same lines again since.

## Key Files Affected

- `internal/cli/ignored_records.go`, `internal/cli/ignored_records_test.go`, `internal/cli/init.go`, `internal/cli/import.go`, `internal/cli/log.go`, `internal/cli/onboard_updates.go`: the ignore-rule warning (bc35a29).
- `internal/converge/branch.go`: `landed`, `landedNudge`, `MergeBack`.
- `internal/converge/converge.go`: `Report.Landed`, set in `inspect`, used in `Sync` and `standingNudges`.
- `internal/converge/branch_test.go`: the squash-merge and fast-forward nudge tests, and a no-`--ff-only` check in the conflict test.
- `internal/cli/spec.go`, `internal/cli/branch_test.go`: spec completion's merge step.
- `internal/agentsmd/readme.md`, `docs/design.md`, `docs/status.md`: the guide fix and both behaviour changes.

## Notes

- `gofmt -l` still flags `internal/checkpoint/checkpoint.go`, which was already misaligned before this work.
- Onboard's ⏳ CHECK THESE has the same ancestry blind spot for squash-merged remote branches; recorded as the todo `recognise_squash_merged_branches_check_these`.
- Scratch projects for these checks need `--single-branch` (or an existing `main`): a staged `init` refuses when the production branch does not exist.

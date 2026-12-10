---
created_at: "2026-12-10T17:18:38+02:00"
user: benjamin_van_heerden
commits: [b95c4e6]
---

# Work Log - Four decisions from the December review

## Goal

Implement the decisions the user made on the review's five open questions (`docs/review-2026-12-10.md`, Improvements 1 to 5).

## What Was Accomplished

- **Checks and the promoted commit.** `checksCover` in `internal/cli/check.go` refuses `mem promote staging` and `mem deploy`, in a project with checks, unless `HEAD` is the commit being promoted and `git status --porcelain` is empty, untracked files included. For `--to <commit>` the error gives `git switch --detach <commit>`. `deploy` checks the clean tree before running the checks and the commit once the staging plan is known.
- **`mem task complete`.** Without paths it commits the task record alone and lists what is left uncommitted; `--all` commits the whole working tree; `--all` with paths is refused. The queue's step for a task that is already done no longer needs to name the spec's folder.
- **Branches cut from a release branch.** `startedFrom` in `internal/converge/branch.go` names the staging, production or base branch a branch was cut from, read from `branch.<name>.merge` and from the first reflog line (`branch: Created from …`). Such a branch is not a feature branch: no rebase onto development, no push while its upstream is that branch (`tracksRelease`), and its own nudge instead of the drift nudge.
- **Servers after a release.** `promotionSteps` stops only this session's servers without asking; detached ones go to the user whatever their connections.

## Decisions

- The user chose refusing over running the checks in a temporary worktree: no worktrees here.
- Untracked files count as uncommitted for the check: a source file that was never added is the usual way checks pass for a commit that cannot build.
- The user declined a rule for who commits a record (Improvement 3): the next commit is never far away when agents work with mem, so `todo new`, `todo delete`, `todo priority`, `spec abandon` and `memory set` stay as they are.
- Commits cannot tell a hotfix cut from production from a feature branch cut from development at the last release, because production is part of development's history. So the rule reads only what Git records about how the branch was made, and a branch made with a bare `git switch -c <name>` is a feature branch as before. Checked against charge_mobile_app, whose `ui-refresh` was created from `HEAD` and tracks `origin/ui-refresh`: unaffected.

## Key Files Affected

- `internal/cli/check.go`, `internal/cli/promote.go`, `internal/cli/deploy.go`, `internal/cli/check_test.go`
- `internal/cli/task.go`, `internal/cli/queue.go`, `internal/cli/task_test.go`
- `internal/converge/branch.go`, `internal/converge/converge.go`, `internal/converge/branch_test.go`
- `internal/cli/servers.go`, `internal/cli/servers_test.go`
- `internal/agentsmd/readme.md`, `docs/design.md`, `docs/status.md`, `.mem/structure.md`

## Notes

- Two existing task tests relied on the old default and now pass `--all`.
- `gofmt -l internal` lists `internal/checkpoint/checkpoint.go`, which this work did not touch.

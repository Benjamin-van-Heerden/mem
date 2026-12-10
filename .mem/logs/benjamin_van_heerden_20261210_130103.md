---
created_at: "2026-12-10T13:01:03+02:00"
user: benjamin_van_heerden
commits: [50be712, 5f3b35c, 98b9f68, "5008462", 7f7967d]
---

# Work Log - Onboard context budget and an adversarial review of mem

## Goal

Stop the onboard context from growing past what an agent's file tool reads at once (EVH-Platform's was 96 KB, 36,182 tokens against a limit of 25,000), and review mem adversarially: find bugs, fix the worst, and propose improvements.

## What Was Accomplished

### Onboard context budget (50be712)

- The cause in EVH-Platform was two nearly finished active specs printed whole (52 KB of 96 KB). Other projects sit near the limit for another reason: structure docs of 49 to 68 KB and 25 to 36 KB of docs, mostly coding guides the Python-harness importer put in `.mem/docs/`.
- Records that have a command to read them whole are cut, with a pointer: active specs share `specBudget` (12,000 bytes) and past it show a digest (2,500 bytes of the body cut at a paragraph, all tasks by title, only the next pending task's description, `mem spec show <spec>`); a log shows 8,000 bytes and names `mem log show`. `excerpt` in `internal/cli/excerpt.go` cuts at a paragraph outside a code fence, leaves no dangling heading and names the sections left out.
- Standing documents are never cut, only flagged: a structure doc over 24 KB and docs over 12 KB get a ⚠️ with their size and an instruction step to offer condensing them or moving guides into skills.
- A context over 50 KB adds a sentence telling the agent to read the file in parts if its tool refuses it.
- EVH-Platform's context on a scratch copy: 96,045 → 45,445 bytes.

### Review

Six reviewers took one area each (work records, releases, syncing, set-up and upgrades, templates/servers/runnables/structure, instructions against behaviour), read it in full and reproduced failures in disposable projects with a development build. 72 findings, 27 fixed in four commits; all of it is in `docs/review-2026-12-10.md` with each finding's state and 32 ranked improvement proposals.

Fixed, each with a focused test:

- **Records (5f3b35c):** lookup no longer acts on a slug prefix or an empty name (`mem todo delete ""` deleted the only todo); `task complete` restores the task when its commit fails; drafts and archived specs refuse completion; `spec complete` moves before it writes the status and takes a free archive slug; the slug `archive` is reserved; `log commit` takes the log by path, leaves out paths Git does not know and reports a failed commit as such; `log new` prints the commit command with its log's name; logs and specs are ordered by instant, not timestamp text; the queue's command for a stalled spec names the spec's folder instead of committing the whole tree.
- **Releases (98b9f68):** production refuses staging commits development lacks; a hotfix on production is divergence, not "already current"; `--confirm` refuses a draft without its marker line, and reads it with CRLF or a BOM; `--version` must come after every released version and have no leading zeros (`CheckNewVersion`); an interrupted push still removes its tag (`context.WithoutCancel`); a timed-out push says so.
- **Syncing (5008462):** a feature branch still behind its own remote copy is not rebased onto development and force-pushed (this deleted another machine's commits from the remote); a rebase, merge or cherry-pick in progress is named and sync changes nothing meanwhile; the base branch is not listed as forgotten; nudges say `mem sync` instead of `git push`.
- **Set-up and servers (7f7967d):** onboard deletes a `CLAUDE.md` only when everything outside the old harness block is also in `AGENTS.md`; `servers stop` never reaches a parent mem runs under or one with a shell or agent among its other children, knows more shells and the multiplexers, and fails on an empty tree; `lsof` and `ps` run with `LC_ALL=C`; `onboard --offline` no longer pushes; `memory set` refuses a line that is only `<mem>` or `</mem>`.

Open findings are recorded as five todos.

## Decisions

- Cut only what has a command that shows the rest (specs, logs). The structure doc and docs are the user's standing instructions: mem flags them when long and never truncates them.
- Budgets are in bytes, not tokens: 65 KB is about 25,000 tokens of this content (2.65 bytes per token measured on the failing file), and the 50 KB read-in-parts threshold leaves margin.
- Record lookup by slug prefix is gone rather than restricted: a destructive command acting on a guess is worse than typing the full slug, and the error offers the candidates.
- A feature branch behind its own remote copy is left alone rather than rebased with a stricter lease: the existing nudge already reports why it could not catch up, and anything automatic there risks the same loss.
- For `CLAUDE.md`, "a copy of the old harness instructions" means every line outside the block also appears in `AGENTS.md`. Any other line was written by the user and the file is kept with the existing ⚠️.
- `publish` takes an explicit `online` argument instead of reading a global, so `--offline` reaches both onboard commits.
- Nothing was released.

## Key Files Affected

- `docs/review-2026-12-10.md`: the review, every finding with its state, and the improvements.
- `internal/cli/excerpt.go`, `internal/cli/onboard_context.go`, `internal/cli/onboard.go`, `internal/cli/spec.go`, `internal/cli/folder.go`: the context budget, digest and flags.
- `internal/work/markdown.go`, `internal/work/spec.go`, `internal/work/log.go`, `internal/cli/task.go`, `internal/cli/log.go`, `internal/cli/queue.go`, `internal/git/git.go` (`Known`): record fixes.
- `internal/release/release.go`, `internal/release/notes.go`, `internal/cli/promote.go`: release fixes.
- `internal/converge/converge.go`, `internal/converge/branch.go`, `internal/cli/onboard_staleness.go`, `internal/cli/onboard_base.go`: sync fixes and wording.
- `internal/cli/claude_md.go`, `internal/agentsmd/agentsmd.go`, `internal/cli/root.go`, `internal/cli/onboard_updates.go`, `internal/servers/snapshot.go`, `internal/servers/stop.go`, `internal/servers/servers.go`: set-up and server fixes.
- `internal/agentsmd/readme.md`, `docs/design.md`, `docs/status.md`, `.mem/structure.md`: kept in step.
- Tests: `onboard_context_test.go` (new), `task_test.go`, `log_test.go`, `promote_test.go`, `onboard_test.go`, `release_test.go`, `branch_test.go`, `snapshot_test.go`, `work_test.go`.

## Notes

- `Unfilled()` recognises only the real template's placeholders, so a test log must be built from the template body, not from a hand-written `{title}`.
- `mem-dev init --single-branch` in a scratch project needs `--no-template`, or it lists templates and clones the public library into the scratch `HOME`.
- The existing CLAUDE.md test used a harness copy with a heading that `AGENTS.md` lacked; its fixture now puts the heading in both, as the harness did.
- The reviewers' scratch projects and reproduction scripts are under the session's scratchpad and will not survive a reboot; the report holds the steps that matter.
- The full suite was not run; the changed packages' tests were (`internal/cli`, `converge`, `release`, `work`, `servers`, `agentsmd`).

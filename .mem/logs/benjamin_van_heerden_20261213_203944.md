---
created_at: "2026-12-13T20:39:44+02:00"
user: benjamin_van_heerden
commits: [66a27a1, 5d58c51, 5a94641, 6eb2aca, fcb1c2f]
---

# Work Log - Remaining findings of the December review

## Goal

Work through what the todo "Work through the remaining findings of the December review" still listed, after the user said to carry on.

## What Was Accomplished

- **Work records (W11 to W14, D3).** `checkpoint.Mark` records what a log or completed task leaves uncommitted in `.mem/local/checkpoint_uncommitted.json`; `Since` counts those files again only once they grow. Completion commits must change `.mem/specs/` only, and a log's whole file name is matched. `Cover` reads back to the last log rather than the last checkpoint, so the log after a spec lists its task commits. `RecordChanges` reports a task added to an existing spec. `parseMarkdown` repairs a top-level value that is not valid YAML as written; `Todos`, `Logs` and `Specs` leave an unreadable file out, and `work.Unreadable` names it for onboard, `todo list` and `spec list`.
- **Releases (R7 in part, R9, R10, R11).** `hooks.PrePush` takes the push URL and guards the project's repository under any remote name or by URL. `hooks.Sync` never removes hooks from a `core.hooksPath` set outside the repository. `github.OpenPRs` requires the head repository to be the project's. `shell.Command` on Windows hands the line to `cmd /S /C` through `SysProcAttr.CmdLine`. `release.yml` pins `goreleaser-action` to the commit of v6.4.0 and GoReleaser to v2.20.6.
- **Set-up (S6, S7, S8, S10, S11 in part, the missing AGENTS.md, the memory fence).** `Guide.Write` and `applyUpdates` compare without CRLF. With a block written by a newer mem, the guides and agent hook entries are left too. `agenthooks.Check` and a trial `agentsmd.Install` run before `mem init` creates a branch. `restoreAgents` brings back a missing `AGENTS.md`. Upgrade todos are dated to the UTC day. `Memories` and `SetMemory` respect code fences. `selfupdate.replace` renames the old binary back when the new one cannot be put in place.
- **Structure and runnables (T9 to T11).** `structure.Diff` counts a moved file as one line, reads at most 1 MB of an untracked file and counts none for a binary one, and passes `core.quotePath=false`. `renderTree` cuts by depth and annotates directories whose contents are left out. `shell.StopTree` kills a timed-out runnable's process group (taskkill on Windows), and cut output stays valid UTF-8.
- **Documentation (D4, D7 to D10).** Long help for `sync`, `update`, `init`, `onboard`, `spec complete`, `log new`, `structure` and `template use`; the managed instructions say how to stop a dev server and what a finished spec is; the guide covers backing out a release and a protected production branch; a rejected release push points to `[release] production_pr`.

## Decisions

- An unreadable task is not left out of its spec: the spec could then be completed without it. Only todos, logs and specs are skipped.
- A log covers everything since the last log, while completed tasks still reset the count that asks for one.
- Upgrade todos are dated to the day rather than given a fixed date, so their age stays true.
- A hook in a shared hooks directory is left in place rather than removed, since it asks mem and mem reads `protect`.

## Key Files Affected

- `internal/checkpoint/checkpoint.go`, `covered.go`; `internal/work/markdown.go`, `changes.go`, `todo.go`, `log.go`, `spec.go`
- `internal/hooks/hooks.go`, `internal/github/github.go`, `internal/shell/`, `.github/workflows/release.yml`
- `internal/agenthooks/`, `internal/agentsmd/agentsmd.go`, `instructions.md`, `readme.md`, `install.md`, `internal/project/patches.go`, `internal/selfupdate/selfupdate.go`
- `internal/structure/structure.go`, `internal/runnables/runnables.go`
- `internal/cli/` (`onboard_updates.go`, `init.go`, `log.go`, `task.go`, `queue.go`, `hook.go`, help texts), `docs/design.md`, `.mem/structure.md`

## Notes

- The Windows changes compile for Windows (`GOOS=windows go vet`) and `internal/shell` has a test that runs there, but nothing ran on Windows: its workflow runs on the staging branch.
- Tests were run per changed package; the whole suite (`mem check`) was not.
- A file rewritten by hand with CRLF shows as modified under `core.autocrlf` even though its content matches; only a checkout made by Git is clean. The CRLF test therefore checks the files out again rather than rewriting them.
- What is left of the review is in the todo, now at low priority.

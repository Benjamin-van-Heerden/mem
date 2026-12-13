---
created_at: "2026-12-13T20:19:36+02:00"
user: benjamin_van_heerden
commits: [4643f15]
---

# Work Log - Set-up fixes: hook handlers, unknown settings, linked AGENTS.md

## Goal

Settle the todo "Stop rewriting files the user also edits" (review findings S1, S2, S4, S5) after the user clarified that mem rewriting the files it manages is intended.

## What Was Accomplished

- **Hook handlers (S2).** `memEntry.mine` now also returns what an entry holds besides mem's part. `commandEntry` returns a Claude Code or Codex matcher group without mem's handler, and `syncEntry` keeps that as a group of its own right after mem's entry, also when mem's hook is turned off.
- **Unknown settings (S4, in part).** `project.UnknownSettings` decodes the config strictly and lists tables and keys mem has no setting for. `unknownSettings` in `internal/cli/check.go` turns them into one ⚠️ line, printed by onboard (before the schema upgrade can write the config), by `mem check` and by the checks of `mem promote staging` and `mem deploy`.
- **Linked AGENTS.md (S1).** `agentsIsAFile` makes `mem init` refuse an `AGENTS.md` that is a link, before anything is changed, with the command that makes it the regular file (`git mv -f <target> AGENTS.md`).

## Decisions

- The user decided that mem rewrites what it manages: `config.toml` loses comments when mem writes it, mem's hook entry is always written as mem defines it (a wrapper around mem's command is reverted), and text typed by hand into the memories block is not kept. Those parts of S2, S4 and S5 are closed without a change.
- A handler sharing mem's group moves to a group of its own rather than staying in place: mem's group keeps mem's matcher, and the user's handlers keep theirs.
- Unknown settings are a warning, not an error, so a config written by a newer mem with a new key still loads.

## Key Files Affected

- `internal/agenthooks/json.go`, `claude.go`, `cursor.go`, `claude_test.go`
- `internal/project/project.go`
- `internal/cli/check.go`, `onboard_updates.go`, `init.go`, `claude_md.go`, `check_test.go`, `onboard_test.go`
- `internal/agentsmd/readme.md`, `docs/design.md`, `.mem/structure.md`

## Notes

- Still open from S5 and recorded in the remaining-findings todo: a memory whose text has a `## ` line inside a code fence is split in two.
- In Codex, a handler that is moved out of mem's group changes place in the hooks file, so Codex asks for its approval once more.
- `mem init --folder` does not check for a linked `AGENTS.md`; a folder project has no commit for the link to fall out of.

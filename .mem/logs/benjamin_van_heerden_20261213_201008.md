---
created_at: "2026-12-13T20:10:08+02:00"
user: benjamin_van_heerden
commits: [fa4ac9d]
---

# Work Log - Template library fixes from the December review

## Goal

Fix the open template findings of `docs/review-2026-12-10.md` (T2 to T8).

## What Was Accomplished

- **Clone refresh (T2, T3).** `Library.refresh` fetches with `--prune`, resets to `@{upstream}` and cleans (`discard`); when that branch is gone and the remote has others, it clones again; an empty library is left as it is. `Open` uses it in place of `pull --ff-only`, and `Promote` does before it writes.
- **Stale clones (T2).** `Library.Stale` is set when the refresh failed or was not asked for. `Sync` then skips "template updated" and "edited on both sides", drops no lock record and forgets no seen change note.
- **Library mistakes (T4).** `Templates` lists a template whose `template.toml` does not parse with `Invalid` set (`Summary` shows it in listings) instead of failing. `syncTemplates` turns an error from `templates.Sync` into a ⚠️ line.
- **Promotion (T3, T5, T6).** A deferred `discard` (or removal of the clone when that fails) runs on every failure after the refresh. `ignoredFiles` (`git ls-files --others --ignored --exclude-standard`) names what a skill's folder holds outside Git; `hashTree` and `copyTree` skip those files. `overriding` refuses a target template that a later one in `use` overrides for the item.
- **Runnables (T7).** `install` takes `enable`: only a first install or a reset adds the `[runnables]` entry. Deleting a template runnable's script removes an entry that still pointed at it.
- **Ignored paths (T8).** `syncTemplates` leaves paths that `.gitignore` covers out of the commit.

## Decisions

- Offline runs count as stale: an update the clone holds waits for an online run. Without the library's commit recorded in the lock, mem cannot tell a clone that is ahead of the project from one that is behind it, and taking the project back is the worse mistake.
- The clone is treated as disposable. Nothing in it is worth protecting from a reset or a fresh clone.

## Key Files Affected

- `internal/templates/library.go`, `sync.go`, `promote.go`, `changes.go`, with `library_test.go` and `sync_test.go`
- `internal/cli/onboard_updates.go`, `internal/cli/template.go`, `internal/cli/init.go`, `internal/cli/template_test.go`
- `internal/agentsmd/readme.md`, `docs/design.md`, `.mem/structure.md`

## Notes

- Left open and recorded in the remaining-findings todo: updating a skill still replaces its whole folder, ignored files included, and sync still rewrites `config.toml` without its comments.
- The new end-to-end tests were checked against the old behaviour by switching two of the fixes off: both failed.

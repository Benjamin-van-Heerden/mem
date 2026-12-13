---
created_at: "2026-12-13T21:15:48+02:00"
user: benjamin_van_heerden
commits: [1d30d1e, dbe22a0]
---

# Work Log - Release v0.21.0

## Goal

Release the December review's fixes, as the user asked with "Full deploy".

## What Was Accomplished

- `mem check` passed on `dev` before the release.
- `mem promote staging` moved `origin/test` to `2a90ceb`. The CI run there failed on Linux and Windows, in two tests added during the review, so the release was held.
- `TestInitRefusesAnAGENTSLinkAndWorksOnceItIsTheRegularFile` created its repository without a Git identity. Git guesses one from the user and host name on a Mac and cannot on a runner, so mem's setup commit failed there and the test read the commit before it. The test now sets `user.name` and `user.email`, and `gittest.Main` writes `user.useConfigOnly = true` into the test home, so a missing identity fails on a Mac too.
- `TestPromoteSendsOnlyTheItemAndLeavesNothingUnpublishedInTheClone` compared a skill file byte for byte, which fails on a Windows checkout with CRLF; it now compares without carriage returns.
- `agentsIsAFile`'s refusal gives `git rm -f AGENTS.md`, then `git mv <target> AGENTS.md` in place of `git mv -f`.
- Staging was promoted again to `dbe22a0`; CI passed on Linux and macOS. `mem promote production --version v0.21.0 --confirm` released it with the notes the user confirmed. The Release workflow succeeded with 7 assets, the first run with the pinned `goreleaser-action` and GoReleaser v2.20.6, and `mem update` installed v0.21.0 here.

## Decisions

- The first diagnosis of the Linux failure was wrong: it blamed `git mv -f` over a link. The commit `1d30d1e` says so in its message, and `dbe22a0` corrects it. The two-command advice stays, since it does not depend on how a Git version treats `-f`.
- The release went out before the Windows run on `dbe22a0` finished. On `1d30d1e` Windows failed only in the identity test, every other package passed there, and that test's fix had passed on Linux.

## Key Files Affected

- `internal/gittest/gittest.go`
- `internal/cli/onboard_test.go`, `internal/cli/template_test.go`, `internal/cli/claude_md.go`
- `docs/design.md`

## Notes

- A test that lets mem commit in a repository made with a bare `git init` must set the repository's identity; `sharedProject` does, a hand-made repository does not.
- `mem promote production` drafts the notes again when staging has moved since the draft, so keep a copy of confirmed notes before promoting staging again.

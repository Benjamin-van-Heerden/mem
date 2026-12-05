---
title: Stop dev servers at promotion and deploy
status: completed
created_at: "2026-12-04T14:33:47+02:00"
updated_at: "2026-12-05T11:05:20+02:00"
completed_at: "2026-12-05T11:05:20+02:00"
---

After a successful mem promote staging, mem promote production and at the end of mem deploy, print 🖥️ DEV SERVERS and the promotion steps from the spec: stop this session's servers and detached servers with no incoming connections now with kill, without asking, and tell the user; list the rest (other live sessions', in use, started some other way) for the user to decide. Tests through the same injectable server list. Update the Releases part of internal/agentsmd/readme.md in the same commit.

## Completion Notes

promotionSteps in internal/cli/servers.go: after a release, this session's servers and detached ones with no incoming connections are named to stop now without asking; the rest (in use, other live sessions', started outside an agent session) are named for the user to decide. mem promote staging and production print 🖥️ DEV SERVERS after a successful push and append the steps to their instruction; mem deploy prints the section at its end with an instruction only when there are steps (no instruction otherwise, as before). Notes drafts and promotion pull requests release nothing yet, so they are unchanged. readme.md Branches and releases and Dev servers updated. Verified with TestReleasesStopTheServersThatAreClearlySafeToStop (promote staging and deploy) and the existing promote and deploy tests (deploy still prints no instruction without servers).

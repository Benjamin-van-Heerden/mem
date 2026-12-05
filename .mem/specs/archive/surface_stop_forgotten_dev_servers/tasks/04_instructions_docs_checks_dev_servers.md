---
title: Instructions, docs and checks for dev servers
status: completed
created_at: "2026-12-04T14:33:47+02:00"
updated_at: "2026-12-05T11:07:31+02:00"
completed_at: "2026-12-05T11:07:31+02:00"
---

Add the Working Guidelines sentence to internal/agentsmd/instructions.md (stop dev servers you no longer need; onboard, log points and promotions list the project's servers, and others are stopped only with the user's agreement). Update docs/design.md, docs/status.md and .mem/structure.md for internal/servers and its uses. Run mem check, make sure the Linux CI either has lsof or skips the integration test, and confirm every Success Criterion against the code.

## Completion Notes

Working Guidelines sentence in instructions.md (stop the dev servers you start once unneeded; others only as the output says and with the user's agreement); docs/status.md, docs/design.md and .mem/structure.md describe internal/servers, cli/servers.go, git.Worktrees and where the section appears. mem check passes on macOS (vet, all tests). The Linux CI runs ubuntu-latest, which ships lsof; the integration test skips without it. Success criteria checked against the code.

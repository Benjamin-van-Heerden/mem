---
title: Run release checks on the commit being promoted
priority: high
created_at: "2026-12-10T13:01:24+02:00"
---

Review finding R1 (docs/review-2026-12-10.md): mem promote staging and mem deploy promote origin/dev or --to, but run [checks] on whatever is checked out, so a stale or dirty checkout passes and ships a teammate's broken commit. Needs the user's decision between refusing unless HEAD matches the promoted commit with a clean tree, and running the checks in a temporary worktree at the promoted commit (which also covers --to). Code: internal/cli/promote.go runChecks, internal/cli/deploy.go.

---
title: Recognise squash-merged branches in CHECK THESE
priority: low
created_at: "2026-12-09T16:21:58+02:00"
---

Onboard's ⏳ CHECK THESE (internal/cli/onboard_staleness.go) finds unmerged remote branches with for-each-ref --no-merged, an ancestry check. A squash-merged branch whose remote copy was kept is listed as probably forgotten once idle for 14 days. Reuse the merge-tree content check from converge.landed (generalised to any ref) to say its changes are already in development and suggest deleting it instead.

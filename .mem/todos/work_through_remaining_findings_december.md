---
title: Work through the remaining findings of the December review
priority: medium
created_at: "2026-12-10T13:01:24+02:00"
---

docs/review-2026-12-10.md lists every finding of the 2026-12-10 adversarial review with its state. Open and not covered by another todo: work records W11 to W14 (work-log nudge never clears with uncommitted files, false checkpoints, Task added never reported, one unreadable record breaks every command), releases R7, R9, R10, R11 and the unpinned goreleaser action, set-up S6 to S8, S10, S11 and the missing AGENTS.md case, structure and runnables T9 to T11, and the documentation gaps D3 to D10. The sync findings C2 to C12 were fixed on 2026-12-10; what is left of them: the push time limits (30 seconds in sync, 60 in a promotion) are fixed, so a pre-push hook slower than that still blocks every push, now with a message that says so. The Improvements section holds 32 ranked proposals. Its five decisions were settled on 2026-12-10: 1, 2, 4 and 5 are implemented (checks refuse a checkout that is not the promoted commit, with no temporary worktree; task complete without paths commits the record alone; branches cut from staging, production or the base do not follow development; only this session's servers are stopped unasked after a release), and 3 was declined: record commands that leave the commit to the next commit stay as they are.

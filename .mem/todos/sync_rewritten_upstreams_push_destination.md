---
title: 'Sync: rewritten upstreams, push destination and non-feature branches'
priority: high
created_at: "2026-12-10T13:01:24+02:00"
---

Open review findings C2 to C8, C11 and C12 in docs/review-2026-12-10.md, all reproduced: a force-pushed upstream is followed silently with --fork-point and drops the user's pushed commits (C2), or dropped commits are pushed back (C3); the conflict nudge for a published feature branch has no publish step and loops (C4); a bare git push follows the branch's tracking config, so a branch tracking origin/dev or origin/main pushes there (C5); a hotfix branch cut from production is rebased onto development (C6); publish commits and pushes on staging or production when the hook is absent (C7); a feature branch merged with a merge commit gets Rebased and no nudge (C8). A rescue ref before each rewrite (improvement 8) would make C2 and C3 recoverable. Code: internal/converge.

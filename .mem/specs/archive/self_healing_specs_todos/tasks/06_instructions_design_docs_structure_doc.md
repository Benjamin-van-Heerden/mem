---
title: Instructions, design docs and structure doc
status: completed
created_at: "2026-12-04T14:10:43+02:00"
updated_at: "2026-12-04T14:21:41+02:00"
completed_at: "2026-12-04T14:21:41+02:00"
---

Per 'Documentation' in the spec: add to internal/agentsmd/instructions.md (lean) one bullet for 'mem task drop' (only when the user decides a task will not be done) and one sentence that onboard and 'mem log new' raise specs and todos that have stood still for 14 days, settled as their output says, with 'mem todo priority' to re-confirm a todo; add the todo sentence to instructions_folder.md. Update docs/status.md and docs/design.md (replace the ⏳ CHECK THESE spec wording; describe the queue, escalation and task drop as implemented) and .mem/structure.md (queue.go, task and todo changes, hook changes). Re-read internal/agentsmd/readme.md end to end for consistency with the earlier tasks. Run 'mem check' and confirm every Success Criterion in the spec against the code.

## Completion Notes

instructions.md gains a task drop bullet and a sentence that onboard and mem log new raise records that stood still under 🧹 QUEUE, with todo priority to re-confirm; instructions_folder.md gets the todo version. docs/status.md and docs/design.md describe task drop, todo review and escalation and a new 'Healing the queue' section, replacing the old ⏳ CHECK THESE spec wording. .mem/structure.md (committed separately, keeping the user's uncommitted mise.toml line out) covers queue.go, task drop, todo review and the hook changes. Re-read readme.md for consistency. Verified: mem check (go vet ./..., go test ./... both pass), go test ./internal/agentsmd, and every Success Criterion checked against the code.

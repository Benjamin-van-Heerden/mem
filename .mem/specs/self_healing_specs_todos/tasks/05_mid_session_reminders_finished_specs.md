---
title: Mid-session reminders for finished specs
status: todo
created_at: "2026-12-04T14:10:43+02:00"
updated_at: "2026-12-04T14:10:43+02:00"
---

Implement step 3 and 4 of 'Where the queue is raised' from the spec. Prompt hook (internal/cli/hook.go): when the user has a finished spec (from readQueue), print one 'mem:' line naming it with 'mem spec complete <spec>' at the next natural stopping point, alongside any work-log line; dedupe through .mem/local/queue_nudge holding the reported slugs, repeating only when the set changes or 24 hours have passed, and remove the marker when nothing is finished. Compaction digest (internal/cli/compact.go): list finished specs and add the step to its instruction, without dedupe. 'mem spec new' and 'mem spec start' print a line naming the user's finished and stalled specs with the command for each; they do not refuse. Leave Cursor's stop hook and post-commit alone. Tests: prompt hook prints once, stays silent on a repeat, prints again for a newly finished spec; digest names finished specs; spec start mentions a finished spec. Update the prompt-hook and compaction parts of internal/agentsmd/readme.md in the same commit.

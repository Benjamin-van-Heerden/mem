---
title: Mid-session reminders for finished specs
status: completed
created_at: "2026-12-04T14:10:43+02:00"
updated_at: "2026-12-04T14:19:44+02:00"
completed_at: "2026-12-04T14:19:44+02:00"
---

Implement step 3 and 4 of 'Where the queue is raised' from the spec. Prompt hook (internal/cli/hook.go): when the user has a finished spec (from readQueue), print one 'mem:' line naming it with 'mem spec complete <spec>' at the next natural stopping point, alongside any work-log line; dedupe through .mem/local/queue_nudge holding the reported slugs, repeating only when the set changes or 24 hours have passed, and remove the marker when nothing is finished. Compaction digest (internal/cli/compact.go): list finished specs and add the step to its instruction, without dedupe. 'mem spec new' and 'mem spec start' print a line naming the user's finished and stalled specs with the command for each; they do not refuse. Leave Cursor's stop hook and post-commit alone. Tests: prompt hook prints once, stays silent on a repeat, prints again for a newly finished spec; digest names finished specs; spec start mentions a finished spec. Update the prompt-hook and compaction parts of internal/agentsmd/readme.md in the same commit.

## Completion Notes

Prompt hook: after the work-log line, readQueue and promptQueueLine print one 'mem:' line for the user's finished specs (git projects only), deduplicated through .mem/local/queue_nudge holding the slugs: silent while the set is unchanged and under 24 hours old, removed when nothing is finished. Compaction digest: the compact hook reads the queue and writeDigest prints 'Finished specs, still open: ...' plus finishedSpecsLine in its instruction. spec new and spec start print 🧹 YOUR OTHER SPECS (otherSpecsSection: finished specs, and stalled specs assigned to the user, other than the one at hand) and add an instruction line; they never refuse. Cursor's stop hook and post-commit unchanged. readme.md hooks and specs text updated. Verified with TestPromptHookRemindsOfFinishedSpecsOncePerChange (once, silent repeat, new spec, after a day, marker removed), TestStartingSpecWorkNamesYourFinishedSpecs, TestCompactDigestNamesFinishedSpecs, and the existing hook, compact and folder tests.

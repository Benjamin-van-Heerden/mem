---
title: "Queue detector and onboard \U0001F9F9 QUEUE"
status: todo
created_at: "2026-12-04T14:10:43+02:00"
updated_at: "2026-12-04T14:10:43+02:00"
---

Implement 'The queue: one detector, used everywhere' and the onboard part of 'Where the queue is raised' from the spec. New internal/cli/queue.go: readQueue(ctx, p, user, now) finding finished specs (yours: assigned to the user or unassigned; others'), stalled active specs (no commit to the spec dir for StaleAfter, with assignee and next pending task), stale drafts (no commit for StaleAfter, or created_at when never committed), and todos due for review (oldest first, at most 5 shown plus a count of the rest); folder projects read todos only and run no Git. writeQueue renders the 🧹 QUEUE section; queueSteps returns the instruction lines worded as in the spec. Onboard: writeContext writes the queue after 📌 OPEN TODOS; writeStaleness keeps only stale branches under ⏳ CHECK THESE; renderOnboardInstruction adds the queue steps after the critical-todo step (finished specs of yours completed even when the user named other work; todo review before new work unless the user decides otherwise); renderFolderInstruction adds the todo step. Rewrite TestOnboardFlagsSpecsAndBranchesThatStoppedMoving for the new wording and cover each kind, the 5-todo batch, others' finished specs, and a folder project (folder_test.go no-Git and no-commit-wording checks must still pass). Update onboard step 5 in internal/agentsmd/readme.md in the same commit.

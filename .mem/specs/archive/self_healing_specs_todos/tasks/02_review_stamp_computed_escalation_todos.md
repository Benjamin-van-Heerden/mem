---
title: Review stamp and computed escalation for todos
status: completed
created_at: "2026-12-04T14:10:43+02:00"
updated_at: "2026-12-04T14:14:34+02:00"
completed_at: "2026-12-04T14:14:34+02:00"
---

Implement 'Reviewing todos and raising their priority' from the spec. internal/work/todo.go: reviewed_at in TodoMeta, LastReviewed(), DueForReview(now), EffectivePriority(now) (one level per full 14 days past the first 14 since LastReviewed, capped at high, critical unchanged, never raised to critical; computed, never written), work.StaleAfter = 14 days, Todos sorted by effective priority then oldest LastReviewed, with a clock tests can set. 'mem todo priority' stamps reviewed_at even when unchanged and says the todo is reviewed and when it is due again. Show raised priorities as 'high (raised from medium)' in onboard's todo table, todo list, todo show (plus 'Last reviewed: N days ago') and log new's list; critical detection stays on the stored priority. Table-driven work tests for escalation (medium 10/30 days, low 30/45 days, high and critical, recent reviewed_at resetting) and sorting; a cli test that todo priority stamps reviewed_at and clears the raise. Must work in folder projects. Update the Todos section of internal/agentsmd/readme.md in the same commit.

## Completion Notes

TodoMeta gains reviewed_at; Todo.LastReviewed, DueForReview, EffectivePriority (one level per full 14 days past the first 14, capped at high, critical untouched, computed and never written) and PriorityLabel ('high (raised from medium)'); work.StaleAfter is 14 days. Todos sort by effective priority, then longest unreviewed. SetTodoPriority stamps reviewed_at, and 'mem todo priority' says the todo is marked reviewed and due again in 14 days. Onboard's todo table, todo list, todo show (with Opened/Last reviewed ... ago) and log new show the label; critical detection stays on the stored priority. readme.md Todos section documents review and escalation. Verified with go test ./internal/work (table test for escalation, sort and reset) and the cli todo tests, including TestAnUnreviewedTodoClimbsUntilItsPriorityIsConfirmed in a folder project with git blocked.

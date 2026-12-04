---
title: Drop a task inside its spec
status: todo
created_at: "2026-12-04T14:10:43+02:00"
updated_at: "2026-12-04T14:10:43+02:00"
---

Implement 'Dropping a task: mem task drop' from the spec. In internal/work/task.go add TaskDropped, DropTask (status, updated_at, dropped_at, '## Dropped' section with the reason) and Task.Closed(); make PendingTasks exclude closed tasks, then check every use of PendingTasks and Done() (task.go, spec.go, compact.go, importer, changes.go). Add 'mem task drop <task> <reason> [--spec]' in internal/cli/task.go: refuse closed tasks, commit only the task record with subject 'Drop task <spec>/<task>' and the reason as body (commitRecord pattern, no Mem-Task trailer, not a checkpoint), run share, and instruct: next pending task, or the Success Criteria check plus 'mem spec complete' when none remain; help and instruction say the user decides to drop. Display: renderSpec '- [~] Title (slug), dropped: <reason>', task list status, taskProgress and task complete count 'closed/total, N dropped'. work.RecordChanges describes 'Task dropped: ...'. spec complete's pending-task refusal adds the task drop hint. Tests: work (DropTask, PendingTasks), cli end to end (drop then spec complete succeeds, refusal on a closed task, spec show rendering, commit holds only the record). Update the Specs and tasks section of internal/agentsmd/readme.md in the same commit.

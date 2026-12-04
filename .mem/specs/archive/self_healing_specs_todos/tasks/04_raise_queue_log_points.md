---
title: Raise the queue at log points
status: completed
created_at: "2026-12-04T14:10:43+02:00"
updated_at: "2026-12-04T14:17:41+02:00"
completed_at: "2026-12-04T14:17:41+02:00"
---

Implement the log-point part of 'Where the queue is raised' from the spec. In 'mem log new' (internal/cli/log.go) print writeQueue after 📌 OPEN TODOS and put queueSteps into the numbered instruction ahead of the step that fills in the log. The finished-spec step says to run 'mem spec complete <spec>' first and that the log being written is the one it asks for, so no second log is started. Keep the existing 'delete todos this work completed' step; the 'mem log commit' step names deleted or re-confirmed todo files. Folder projects get the todo part only. Tests: log new output with a finished spec, a stalled spec and todos due for review, in a Git and a folder project. Update the Work logs section of internal/agentsmd/readme.md in the same commit.

## Completion Notes

mem log new reads the queue after its 📌 OPEN TODOS list, prints 🧹 QUEUE and puts logQueueSteps ahead of the step that fills in the log; the finished-spec step says to do it first and that the log being written is the one spec complete asks for, so no second log is started. The commit step names todos added, deleted or re-confirmed. Folder projects get the todo part only, with no commit wording. readme.md Work logs section updated. Verified with TestLogNewRaisesTheQueueBeforeTheLogIsWritten (finished, stalled and due-todo steps numbered before the log step) and TestFolderLogNewRaisesTodosDueForReview (git blocked), plus the existing log and folder tests.

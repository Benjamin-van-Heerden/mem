---
title: Self-healing specs and todos
status: completed
assigned_to: benjamin_van_heerden
created_at: "2026-12-04T14:08:29+02:00"
updated_at: "2026-12-04T14:21:47+02:00"
completed_at: "2026-12-04T14:21:47+02:00"
---

## Overview

In mem projects, specs and todos pile up when nobody is actively working on them. A survey of 21 local mem projects on 2026-12-04 found:

- Every stalled active spec was one task from the end: checkout_cover 8/9 (since 25 Oct), research_that_reads_rendered_pages 3/4 and self_host_dna_server_its_own 9/10 (since 10 Nov). In each case the open task waits on the user, a release or a live server ("live check on the server", "sandbox end-to-end", "server hardening").
- Drafts are left lying around, including one with all of its tasks done (ev-server persist_chargingstationinactive_flag, since July) and an empty one from July.
- About 145 open todos, almost none with a priority. studii-tan still has todos from February.

There are three causes:

1. **A spec cannot close while any task is pending.** `mem spec complete` refuses, and the last task is often one the agent cannot do alone. The agent stops and asks, the session ends, and nobody comes back.
2. **The queue is invisible after onboard.** The prompt hook, the compaction digest and the commit nudges only talk about work logs. ⏳ CHECK THESE lists only active specs, and only after 14 days. Onboard's instruction then says "summarize and ask", so the section reads as decoration.
3. **Nobody ever re-checks an old todo.** `mem log new` asks only whether *this* work finished a todo. There is no record that a todo was looked at, so a reminder would repeat forever and agents would learn to ignore it.

This spec makes mem self-healing. mem detects records that have stood still and raises them at onboard and at log points, and briefly mid-session for finished specs. Its instructions tell the agent what to do with each one: complete a finished spec right away, and put stalled work to the user as a concrete decision. Todos that go unreviewed climb in priority until someone decides on them.

Specs and todos stay separate systems. A spec is self-contained planned work, and a todo is a one-off, ad hoc item. Nothing moves a spec's tasks into todos.

## Goals

- A spec whose tasks are all done never stays open: the agent completes it as soon as mem notices.
- A spec whose open work has stood still for 14 days, and a draft untouched for 14 days, are put to the user as a decision. Each decision has a command that records it.
- A task that will not be done can be dropped inside its spec with a reason, so the spec can still complete. The decision stays in the spec's own record.
- Every todo is looked at at least every 14 days. Each look ends in a decision: delete it (done or obsolete) or re-confirm its priority. A todo left unreviewed climbs in priority, capped at high.
- The queue is raised automatically at onboard and at each work-log point, and a finished spec is also raised mid-session. The agent's instructions say what to do, so the queue heals without the user asking.

## Technical Approach

### One window: 14 days

One constant covers every record: `work.StaleAfter = 14 * 24 * time.Hour`. Stalled specs, stale drafts and todos due for review all use it. ⏳ CHECK THESE keeps its own 14-day window for branches.

### Dropping a task: `mem task drop`

- `work.TaskDropped = "dropped"`. `work.DropTask(t, reason)` sets the status, `updated_at` and a new `dropped_at`. It appends `## Dropped` with the reason to the body.
- `Task.Done()` keeps meaning completed. A new `Task.Closed()` is completed or dropped. `PendingTasks` returns the tasks that are not closed. That lets `spec complete`, `task complete`'s count, the compaction digest's progress and `spec start` treat dropped tasks as settled without further changes. Check every use of `PendingTasks` and `Done()` in the code.
- `mem task drop <task> <reason> [--spec <spec>]` (`internal/cli/task.go`) refuses a task that is already closed. It commits only the task record, with subject `Drop task <spec>/<task>` and the reason as the body, through the existing `commitRecord` pattern, then runs `share` as `task complete` does. It is **not** a work-log checkpoint: don't add it to `checkpoint.completions`, and don't give it the `Mem-Task` trailer. Its instruction depends on what is left. With pending tasks, it names the next one. With none, it gives the same two steps `task complete` gives when all tasks are done: check the Success Criteria, then `mem spec complete`. Its help and instruction say that the user decides when to drop a task: an agent proposes it and never drops a task on its own.
- Display. `renderSpec` lists a dropped task as `- [~] Title (slug), dropped: <reason>`, read from the `## Dropped` section. `task list` shows its status `dropped`. `taskProgress` and `task complete`'s count stay "closed/total" and add ", N dropped" when N > 0, for example `8/9, 1 dropped`. `work.RecordChanges` (`changes.go`) describes the change as `Task dropped: …`, in the same style as `Task completed: …`.
- `spec complete`'s refusal over pending tasks also says: "If the user decides a task will not be done, drop it with `mem task drop <task> \"<reason>\"`".

### Reviewing todos and raising their priority

- `TodoMeta.Reviewed string \`yaml:"reviewed_at,omitempty"\``. `Todo.LastReviewed()` returns `reviewed_at`, or `created_at` when it is missing.
- `Todo.DueForReview(now)` is true when more than `StaleAfter` has passed since `LastReviewed()`.
- `Todo.EffectivePriority(now) (priority string, raised bool)`. The stored priority (`Priority()`, medium when unset) goes up one level for every full `StaleAfter` past the first `StaleAfter` since `LastReviewed()`. For a todo last reviewed `d` ago, that is `max(0, floor(d/14d) - 1)` levels. It is capped at **high**. Critical stays critical, and escalation never produces critical, because critical takes over onboard. So a medium todo is high at 28 days, and a low one is medium at 28 days and high at 42. This is computed when mem displays and sorts todos and is never written to the file, so it causes no commits or merge conflicts.
- `work.Todos` sorts by effective priority (most urgent first), then by `LastReviewed()` (oldest first). It takes `now` from a package-level clock the tests can set, or from a parameter; pick whichever fits the package best.
- Wherever a todo's priority is shown (onboard's table, `todo list`, `todo show`, `log new`'s list, the 🧹 QUEUE section), a raised priority reads `high (raised from medium)`. `todo show` also prints `Last reviewed: N days ago`.
- `mem todo priority <todo> <priority>` sets the stored priority **and** stamps `reviewed_at` to now, even when the priority is unchanged. It is how an agent re-confirms a todo after reviewing it. Its output says the todo is marked reviewed and when it is due again. `todo new` needs no `reviewed_at`, because `created_at` serves.
- Critical-todo detection keeps using the stored priority.

### The queue: one detector, used everywhere

A new file, `internal/cli/queue.go`, holds a `queue` value and `readQueue(ctx, p, user, now)`. In a folder project, it reads todos only and runs no Git. It finds:

- **Finished specs:** open specs (draft or active) with at least one task, all of them closed. They are split into *yours* (assigned to the user, or unassigned) and *others'* (assigned to someone else).
- **Stalled specs:** active specs with pending tasks whose directory has had no commit for `StaleAfter`. Use the same `git log -1 --format=%ct -- <spec dir>` measure as today. Each is listed with its assignee and the next pending task.
- **Stale drafts:** draft specs that are not finished and have had no commit for `StaleAfter`. A draft that was never committed is measured from its `created_at`.
- **Todos due for review:** `DueForReview(now)`, oldest `LastReviewed()` first. The queue holds all of them, but the agent is shown **at most 5** per checkpoint (`reviewBatch = 5`), plus the count of the rest. That way a backlog of 20+ clears over a few checkpoints instead of swallowing one session.

`writeQueue(out, q)` renders a `🧹 QUEUE` section with one subsection per non-empty kind, and reports whether it wrote anything. `queueSteps(q)` returns the agent instruction lines. Onboard, `log new` and the compaction digest share both. The wording of the steps:

- **Finished specs (yours):** check each spec's Success Criteria against the code and run `mem spec complete <spec>` now, without asking first. Afterwards, tell the user which specs were completed. If a criterion does not hold, tell the user instead of completing the spec.
- **Finished specs (others'):** tell the user the spec looks finished and that its assignee should complete it.
- **Stalled specs:** put each one to the user with its next task, and record what they decide:
  - do the task now;
  - it is already done (`mem task complete <task> "<what the user confirmed>"`);
  - it will not be done (`mem task drop <task> "<reason>"`);
  - abandon the spec (`mem spec abandon <spec> --reason "…"`).
- **Stale drafts:** ask the user whether to start the draft (`mem spec start`) or abandon it.
- **Todos due for review:** check each listed todo against the code and the project's state. Delete the ones that are done (`mem todo delete`) and tell the user. Ask the user about the ones that look obsolete or need a judgement. Re-confirm the ones that are still needed with `mem todo priority <todo> <priority>`, choosing the priority again. Commit the changed todo files with the next commit or log.

### Where the queue is raised

1. **Onboard** (`onboard_context.go`, `onboard.go`, `folder.go`). `writeContext` calls `writeQueue` after 📌 OPEN TODOS. The spec lines leave `writeStaleness`, which keeps only the stale branches under ⏳ CHECK THESE. `contextState` carries the queue. The agent instruction adds the queue steps after the critical-todo step and before the summary.
   - Completing finished specs of yours comes first and is done even when the user has already named other work, because it is bookkeeping.
   - The remaining items are raised with the user in the response. Todo review is done before taking up new work, unless the user decides otherwise.
   - Folder projects get the todo part only, and `renderFolderInstruction` adds the todo step.
2. **Log points** (`log.go`, `log new`). After 📌 OPEN TODOS, `log new` prints `writeQueue` and adds the queue steps to its numbered instruction, ahead of the step that fills in the log. Since completing a spec asks for a work log, the finished-spec step says: "run `mem spec complete <spec>` first: the log you are writing is the one it asks for, so do not start another". The existing "delete todos this work completed" step stays. The `mem log commit` step names the todo files deleted or re-confirmed. Folder projects get the todo part.
3. **Mid-session, finished specs only.**
   - The prompt hook (`hook prompt`) prints one `mem:` line when the user has a finished spec. For example: `mem: spec X has all its tasks closed but is still open; check its Success Criteria and run mem spec complete X at the next natural stopping point.` The line joins the work-log line when both apply. To avoid nagging, `.mem/local/queue_nudge` records the finished-spec slugs last reported, and the line repeats only when that set changes or 24 hours have passed. Remove the marker when nothing is finished.
   - The compaction digest prints the same finding without the dedupe, and adds the step to its instruction.
   - Don't add Cursor's stop hook or the post-commit hook.
4. **Starting other spec work.** `spec new` and `spec start` print a line under their output when the user has finished or stalled specs, naming them and the command for each. They do not refuse.

### Documentation, in the same commit as each behaviour

- `internal/agentsmd/readme.md` (see the mem-guide memory):
  - Specs and tasks: the `dropped` status, `mem task drop`, and the refusal's new hint.
  - Todos: `reviewed_at`, review, escalation, and `todo priority` as re-confirmation.
  - Onboard step 5: the 🧹 QUEUE section.
  - Work logs: `log new`'s queue.
  - The prompt hook.
- `internal/agentsmd/instructions.md`, kept lean: one bullet in Specs, Tasks and Todos for `mem task drop` (only when the user decides a task will not be done). One sentence saying that onboard and `mem log new` raise specs and todos that have stood still for 14 days, and that the agent settles each as their output says, re-confirming a todo with `mem todo priority`. `instructions_folder.md` gets the todo sentence.
- `docs/status.md` and `docs/design.md`: replace the ⏳ CHECK THESE spec wording and describe the queue, escalation and task drop as implemented.
- `.mem/structure.md`: `queue.go`, the task and todo changes, and the hook changes.

## Success Criteria

- `mem task drop <task> "<reason>"` marks the task `dropped` with `dropped_at` and a `## Dropped` reason, then commits only the task record and pushes. `mem spec complete` succeeds when every task is completed or dropped. `spec show` shows `[~] … dropped: <reason>`, and progress reads `8/9, 1 dropped`.
- `mem todo priority` stamps `reviewed_at`. A medium todo last reviewed 30 days ago shows and sorts as `high (raised from medium)`. A low one at 30 days is medium, and at 45 days high. A critical one stays critical, and no todo is ever raised to critical. Re-confirming drops a todo back to its stored priority and takes it out of the review list.
- Onboard shows 🧹 QUEUE for each kind of item: a finished spec (yours and others'), an active spec unchanged for 14 days, a draft unchanged for 14 days, and todos due for review, with at most 5 todos listed and the rest counted. Its instruction carries the matching steps, and finished specs of yours are completed even when the user has already named work. ⏳ CHECK THESE no longer lists specs and still lists stale branches.
- `mem log new` lists the same queue and puts its steps before the log-writing step. The finished-spec step says not to start a second log.
- The prompt hook prints the finished-spec line once. It stays silent on the next prompt while nothing has changed, and prints again when a new spec finishes or after 24 hours. The compaction digest names finished specs.
- `spec new` and `spec start` name the user's finished and stalled specs.
- Folder projects show the todo review and escalation, with no spec wording and no Git. `internal/cli/folder_test.go` still passes its no-Git and no-commit-wording checks.
- `readme.md`, `instructions.md`, `instructions_folder.md`, `docs/status.md`, `docs/design.md` and `.mem/structure.md` describe the behaviour as built.
- `go vet ./...` and `go test ./...` pass (`mem check`).

## Notes

- Decided with the user on 2026-12-04:
  - one 14-day window for specs and todos;
  - no moving tasks into todos, because specs and todos stay separate;
  - add `mem task drop`;
  - escalation is capped at high;
  - agents complete finished specs and delete todos the code shows are done without asking, and report afterwards, while judgement calls go to the user;
  - re-confirmation uses `mem todo priority`, not a new command.
- Escalation is computed rather than written, so the files never change on their own. This avoids commit churn and conflicts between teammates.
- After release, existing projects will find most todos due for review at once, and many raised to high. That is intended: they have gone unreviewed. The batch of 5 keeps each checkpoint short.
- Out of scope: Cursor's stop hook, the post-commit hook, release-time reminders, and any auto-completion done by mem itself. mem only detects and instructs, and the agent acts.
- `TestOnboardFlagsSpecsAndBranchesThatStoppedMoving` in `internal/cli/onboard_staleness_test.go` asserts today's spec wording under ⏳ CHECK THESE. Update it to the new 🧹 QUEUE wording rather than keeping both.

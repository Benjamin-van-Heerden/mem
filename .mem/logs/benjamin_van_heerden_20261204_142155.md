---
created_at: "2026-12-04T14:21:55+02:00"
user: benjamin_van_heerden
spec: self_healing_specs_todos
---

# Work Log - Self-healing specs and todos

## Goal

Stop specs and todos piling up in mem projects. Make mem detect records that have stood still and instruct agents to settle them: complete finished specs, put stalled work to the user, and review old todos.

## What Was Accomplished

### Survey (2026-12-04, 21 local mem projects)

- Every stalled active spec was one task from the end, and that task waited on the user, a release or a live server:
  - studii-next checkout_cover, 8/9;
  - EVH-Platform research_that_reads_rendered_pages, 3/4;
  - EVH-Platform self_host_dna_server_its_own, 9/10.
- Drafts lay around, including ev-server persist_chargingstationinactive_flag with all 3 tasks done since July.
- About 145 open todos, almost none with a priority. Some dated from February.
- There were three causes:
  - `spec complete` refuses while any task is pending.
  - Nothing raised the queue after onboard.
  - Nothing ever re-checked an old todo, and there was no record of a review.

### `mem task drop` (c7c87aa)

- `work.TaskDropped`. `DropTask` sets status, `dropped_at` and a `## Dropped` reason section.
- `Task.Closed()` is completed or dropped, and `PendingTasks` excludes closed tasks. That covers `spec complete`, the progress counts and the digest.
- `mem task drop <task> <reason>` commits only the task record (`Drop task <spec>/<task>`). It has no `Mem-Task` trailer, so it is not a work-log checkpoint. It then shares, and `afterTask` names the next task or the spec-complete steps.
- `spec show` renders `- [~] … dropped: <reason>`. Progress reads `2/2, 1 dropped`.
- `RecordChanges` reports `Task dropped in <spec>: <title>`.
- The `spec complete` refusal now hints at `task drop`.
- `commitRecord` prints only the subject line.

### Todo review and escalation (dbd06d4)

- `TodoMeta.Reviewed` (`reviewed_at`) is stamped by `SetTodoPriority`.
- New: `LastReviewed`, `DueForReview` (more than `work.StaleAfter` = 14 days) and `EffectivePriority`.
  - The priority goes up one level per full 14 days unreviewed beyond the first 14. It is capped at high, and critical is never produced.
  - It is computed and never written to the file.
- `PriorityLabel` shows it as `high (raised from medium)`.
- `Todos` sorts by effective priority, then the longest unreviewed.
- `todo show` prints `Opened:` and `Last reviewed: … ago`.

### The queue (3dbd1d6, 6459ca3, 9d6d3eb)

- `internal/cli/queue.go`: `readQueue` finds:
  - finished specs, split into the user's or unassigned, and others';
  - active specs and drafts with no commit to their directory for 14 days (`created_at` when never committed);
  - todos due for review.
- `writeQueue` renders 🧹 QUEUE with at most 5 todos plus a count of the rest. `queueSteps` words the steps.
- Onboard:
  - shows the queue after 📌 OPEN TODOS;
  - `onboardQueueSteps` completes finished specs even when the user named other work, and does the todo review before new work;
  - ⏳ CHECK THESE now lists only stale branches;
  - folder projects get todos only.
- `log new` shows the queue and puts `logQueueSteps` before the log-writing step. When a spec is completed there, it says not to start a second log.
- The prompt hook's `promptQueueLine` reminds the agent of finished specs. `.mem/local/queue_nudge` keeps it to once per set of specs, or once a day.
- The compaction digest names finished specs.
- `spec new` and `spec start` print 🧹 YOUR OTHER SPECS.

### Docs (0e274e8, 33ff4cd)

- `readme.md` was updated in each task commit.
- `instructions.md` and `instructions_folder.md` gained short `task drop` and queue lines.
- `docs/design.md` has a new "Healing the queue" section, and `docs/status.md` and `.mem/structure.md` are updated.
- `mem check` passed: `go vet ./...` and `go test ./...` (32 s).

## Decisions

- **Specs and todos stay separate.** There is no `--defer` that turns leftover tasks into todos. A task that will not be done is dropped inside its spec, with the reason, so the decision stays in the spec's record.
- **One 14-day window** for stalled specs, drafts and todo reviews. The user rejected 30 days for todos.
- **Escalation is capped at high,** because critical takes over onboard. It is computed rather than written, so there are no commits and no merge conflicts between teammates.
- **Re-confirming a todo reuses `mem todo priority`,** with no new command.
- **Agents complete finished specs and delete todos the code shows are done without asking, then report.** Stalled specs, drafts and obsolete-looking todos go to the user.
- **Todos are reviewed in batches of 5 per checkpoint,** so the backlog in existing projects (most todos overdue at release) clears over a few sessions.
- **mem only detects and instructs.** It never completes, drops or deletes records itself.

## Key Files Affected

- `internal/cli/queue.go` (new): queue detection, rendering, steps and reminders
- `internal/work/task.go`, `todo.go`, `changes.go`: dropped tasks, todo review and escalation
- `internal/cli/task.go`, `spec.go`, `todo.go`, `log.go`, `onboard.go`, `onboard_context.go`, `onboard_staleness.go`, `folder.go`, `hook.go`, `compact.go`, `sync.go`
- Tests: `internal/work/work_test.go`, `changes_test.go`; `internal/cli/task_test.go`, `todo_test.go`, `onboard_staleness_test.go`, `log_test.go`, `hook_test.go`, `compact_test.go`
- `internal/agentsmd/readme.md`, `instructions.md`, `instructions_folder.md`, `docs/design.md`, `docs/status.md`, `.mem/structure.md`
- `mise.toml` and `.tool-versions` are the user's own uncommitted switch from asdf to mise, not part of this work.

## Notes

- `.mem/structure.md` holds the user's uncommitted `mise.toml` line. The structure-doc commit (0e274e8) was staged with `git update-index` from a copy that kept `.tool-versions`, so that line stayed out.
- `git commit -- <paths>` (which `mem task complete` uses) commits the working-tree file. That is why the structure doc could not go through `task complete` without pulling in the user's line.
- The running mem on PATH is v0.17.0, so this session's own onboard and `log new` do not show the queue yet. It arrives with the next release.

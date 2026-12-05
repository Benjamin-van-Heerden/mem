---
title: Stop dev servers through mem
status: completed
assigned_to: benjamin_van_heerden
created_at: "2026-12-05T14:52:07+02:00"
updated_at: "2026-12-05T15:27:30+02:00"
completed_at: "2026-12-05T15:27:30+02:00"
---

## Overview

v0.18.0 lists the project's dev servers under 🖥️ DEV SERVERS. Each one has a STOP column holding `kill <pid>`, aimed at the wrapper that started it, such as `bun run dev`. Two problems with a bare `kill`:

- **It may leave the server running.** A wrapper that does not forward SIGTERM exits on its own. Its `next-server` child is then reparented to pid 1 and keeps running as a new detached server, which is exactly the pile-up the feature exists to prevent.
- **It accepts any pid.** Nothing stops the agent from signalling a pid that was reused, a shell, an agent, or a process outside the project.

`mem servers stop <pid>...` replaces it. It stops a listed server together with the process that started it and everything under that process. It confirms what actually stopped. It refuses any pid that is not one of the project's dev servers at that moment. The agent needs one command to be allowed instead of `kill` with arbitrary pids. If Windows detection is added later, the agent's instructions do not change.

The command is printed only as part of the 🖥️ DEV SERVERS output and its instructions, and in the mem guide (`readme.md`), CLI help and docs. It is **not** added to the managed instructions (`internal/agentsmd/instructions.md`, which becomes `AGENTS.md`): the user decided this on 2026-12-05. The existing Working Guidelines sentence stays as it is, since it names no command.

## Goals

- Stopping a listed dev server stops its whole tree, the wrapper and every descendant, and nothing else.
- mem stops only what it lists: pids outside the project's current dev servers are refused.
- The 🖥️ DEV SERVERS section and its instructions use `mem servers stop`. No `kill <pid>` remains anywhere in mem's output.

## Technical Approach

### `internal/servers`: stopping

Add `Stop(ctx, roots []string, pids []int) ([]Stopped, error)`, or a similar shape, next to `Find`.

- **Fresh look-up.** Take a new snapshot with the same calls as `Find`, so that `Find` and `Stop` share one snapshot-building function rather than duplicating it. Each requested pid must be the `PID` of a server in that snapshot's `servers()`. Accept the listed server's `Stop` pid as well, since earlier output printed it. If any requested pid is not one of them, return an error naming those pids and stop **nothing**. Validation is all or nothing.
- **The tree.** Stop the server's `Stop` target and all its descendants, worked out from the snapshot's `procs` by ppid. Collect the tree before signalling, because children are reparented once their parent dies. Never include an agent, pid 1 or mem's own ancestors. The tree cannot contain them under the current `stopTarget` rules, but check anyway: this is the guard that matters. A shell *under* the stop target belongs to the server (`sh -c "next dev"` from `npm run`) and is stopped with it; the shells that must never be stopped are the ones above it, which `stopTarget` already never walks into.
- **Do not signal a process group.** The agent's shell tool often runs commands without job control, so the server may share a process group with the agent's shell. Killing the group would take the shell with it. Signal pids one by one.
- **Signals.**
  1. Send SIGTERM to every process in the tree.
  2. Poll with signal 0 every 100 ms for up to 5 seconds.
  3. Send SIGKILL to the survivors and poll briefly again.
  4. Treat ESRCH as already gone. Report EPERM and anything still alive as not stopped.
- **Result.** For each requested server, report its pid, command, the tree pids, and how it ended: stopped, force-stopped (it needed SIGKILL), or not stopped (with the pids still alive).
- **Other operating systems.** On anything but macOS and Linux, `Stop` returns an error saying dev servers are only found on macOS and Linux. It never signals anything. Windows support (detection, then `taskkill /T /PID`) is a separate todo.
- **Tests.**
  - Pure tests for collecting the tree from fixture `procs`. The tree includes grandchildren and excludes siblings, the parent shell and agents.
  - Pure tests for refusing unlisted pids.
  - An integration test (macOS and Linux, skipped without `lsof`), extending `find_test.go`'s helper mode. It starts a wrapper child that starts a listener grandchild and ignores SIGTERM, both in a temp repository. It calls `Stop` with the listener's pid and checks that both processes are gone, the wrapper by SIGKILL. A second listener outside the roots, passed to `Stop`, is refused and still running.

### `internal/cli`: the command and the section

- **`mem servers stop <pid>...`** goes in a new `servers` command group. It takes the project's roots the way `projectServers` does, through a replaceable package variable as with `findServers`, so CLI tests can fake it.
  - It prints a short report: one line per server saying what was stopped, and how.
  - It exits non-zero when a pid is refused or a process could not be stopped.
  - Its help says what is stopped and what is refused.
  - `servers` goes in `notInFolder`, since folder projects have no dev servers. `internal/cli/folder_test.go` must still pass.
- **`writeServers`.**
  - Drop the STOP column. The PID column is what the command takes.
  - Under the table, print one line: "Stop a server with `mem servers stop <pid>`: it stops the process that started it and everything under it, and confirms what stopped."
  - The quiet count line is unchanged.
- **`serverSteps`.** "Stop a server only once the user agrees, with `mem servers stop <pid>`. Never stop a process any other way."
- **`promotionSteps`.** Give the exact command for the safe servers, for example "stop … now, without asking: `mem servers stop 911 913`", and tell the agent to report to the user what the command says it stopped. The rest are listed for the user as today.
- **Tests.** Update `internal/cli/servers_test.go` for the new section and steps. Add a test that `mem servers stop` with a fake stopper prints its report and exits non-zero on a refused pid.

### Documentation, in the same commit as the behaviour

- **`internal/agentsmd/readme.md`, the mem guide:** the Dev servers section describes `mem servers stop` (whole tree, refusal of unlisted pids) instead of `kill`. Do the same where Branches and releases mention stopping servers.
- **`docs/design.md`:** the Dev servers paragraph ("mem prints `kill <pid>` and never stops anything itself" changes).
- **`docs/status.md`:** the Dev servers bullet.
- **`.mem/structure.md`:** `internal/servers` (`Stop`, the shared snapshot) and `internal/cli` (the `servers` group).
- **`internal/agentsmd/instructions.md`:** no change. The command does not go into AGENTS.md.

## Success Criteria

- `mem servers stop <pid>` stops the listed server's `Stop` target and every descendant, and nothing else. SIGTERM comes first, and SIGKILL after 5 seconds for survivors. No process group is signalled.
- A pid that is not a current dev server of the project or its worktrees is refused, and nothing is stopped in that call. The exit status is non-zero.
- The report says, per server, whether it stopped, needed SIGKILL, or could not be stopped.
- Unit tests cover tree collection (grandchildren included; siblings, shells and agents excluded) and refusal. The integration test stops a wrapper that ignores SIGTERM together with its listener, and refuses a listener outside the roots, which keeps running. It is skipped without `lsof` and off macOS and Linux.
- 🖥️ DEV SERVERS has no STOP column and no `kill`. Its single line names `mem servers stop <pid>`. `serverSteps` and `promotionSteps` use the command, the latter with the exact pids. `grep -rn '"kill ' internal/cli` finds nothing.
- On other operating systems `mem servers stop` signals nothing and says why. In folder projects it is refused like the other Git-only commands, and `folder_test.go` passes.
- `instructions.md` does not mention `mem servers stop`. `readme.md`, `docs/design.md`, `docs/status.md` and `.mem/structure.md` describe the command as built.
- `mem check` passes.

## Notes

- Decided with the user on 2026-12-05, after v0.18.0 shipped the `kill` version: add a mem command for stopping. The reasons are that it stops the whole tree, refuses pids it did not list, and needs one command to be allowed. It is printed in the dev-servers output only, not in AGENTS.md.
- Earlier (2026-12-04) the user had chosen plain `kill` with no mem command. This spec reverses that.
- A stop command does not make the feature OS-agnostic by itself: detection uses `lsof` and `ps` and finds nothing on Windows, where the working directory of another process is hard to read. Windows detection is tracked as its own todo.
- The rules of the v0.18.0 feature are unchanged:
  - the agent still asks before stopping anything outside a release;
  - after a release it still stops only this session's servers and detached ones with no connections;
  - the portless proxy (detached, in use) is never stopped automatically.

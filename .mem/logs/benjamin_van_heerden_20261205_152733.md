---
created_at: "2026-12-05T15:27:33+02:00"
user: benjamin_van_heerden
spec: stop_dev_servers_through_mem
---

# Work Log - v0.18.0 release and mem servers stop

## Goal

Release v0.18.0, which includes self-healing specs and todos and the 🖥️ DEV SERVERS listing. Then replace the `kill <pid>` that listing printed with a mem command that stops a server's whole tree and refuses anything it did not list.

## What Was Accomplished

### Release v0.18.0

- `mem promote staging`: the checks passed and staging moved to a3cb9b8.
- `mem promote production --version v0.18.0`: notes rewritten as a user-facing summary, then `--confirm`.
- The release workflow succeeded, and `mem update` installed v0.18.0.

### `servers.Stop` (`internal/servers/stop.go`)

- `Find` and `Stop` share `look(ctx, roots) (snapshot, []Server)`.
- `pick` validates every pid against a fresh snapshot, accepting a listed server's PID or its stop target. It is all or nothing: any unlisted pid gives `not a dev server of this project: …; nothing was stopped`. There is one target per stop pid.
- `snapshot.tree(pid)`: the stop target and its descendants by ppid, collected before any signal. Agents, pid 1 and mem's ancestors are left out. A shell *under* the target, such as `sh -c "next dev"`, is part of the server.
- `terminate`:
  - sends SIGTERM to each pid on its own, never to a process group;
  - polls every 100 ms for `grace` (5 s);
  - sends SIGKILL to survivors and polls again for 1 s;
  - returns `Stopped`, `ForceStopped` or `NotStopped` with the pids still alive.
- `running`: signal 0 first, then `ps -o pid=,stat=` so that zombies count as gone.
- Off macOS and Linux, `Stop` returns `ErrUnsupported` and signals nothing.

### `mem servers stop <pid>...` (`internal/cli/servers.go`)

- A new `servers` group, added to `notInFolder`. It calls the replaceable `stopServers` with `git.Worktrees`.
- It prints 🛑 DEV SERVERS STOPPED, with ✔ or ✘ per server and its process pids.
- It fails when a pid is refused or a server is still running.
- 🖥️ DEV SERVERS no longer has a STOP column. One line under the table names `mem servers stop <pid>`.
- `serverSteps`: "Stop a server only once the user agrees, with `mem servers stop <pid>`. Never stop a process any other way."
- `promotionSteps`: gives the exact `mem servers stop 650 913` for the safe servers.

### Tests

- Pure tests over the ps fixture:
  - `tree(911)` = 911, 912, 913;
  - an agent or mem's shell gives no tree;
  - `pick` refuses unlisted pids and dedupes by stop target.
- Integration test, using a new wrapper helper mode in `find_test.go` (it ignores SIGTERM and starts a holding listener):
  - `Stop` with the inside server and an outside one is refused, and both keep running;
  - `Stop` with the inside server alone ends `ForceStopped`, and both the wrapper and its listener are gone;
  - the outside server still runs.
- CLI: the section and step assertions are updated, and a command test uses a fake stopper.
- `mem check` passes, and `GOOS=windows` and `GOOS=linux` `go vet ./...` pass.

### Docs

`readme.md` (the Dev servers section), `docs/design.md`, `docs/status.md` and `.mem/structure.md` are updated. `instructions.md` does not mention the command.

## Decisions

- **A mem command replaces `kill`** (the user, 2026-12-05, reversing the 2026-12-04 choice). Three reasons:
  - a wrapper that does not forward SIGTERM leaves its server running under pid 1;
  - raw `kill` accepts any pid;
  - one command is easier to allow.
- **The command is printed only in the dev-servers output** and documented in the guide and docs, **not in AGENTS.md** (the user).
- **Windows detection is a separate low-priority todo.** A stop command alone does not make the feature OS-agnostic, because detection needs `lsof` and `ps` and Windows hides other processes' working directories.
- **No process-group signalling.** A server started by the agent's shell tool without job control shares that shell's group.
- **Shells below the stop target are stopped with the server.** Only shells above it must never be stopped. The spec's wording was refined to say so.

## Key Files Affected

- `internal/servers/servers.go`: `look` and `supported` were split out of `Find`.
- `internal/servers/stop.go` (new): `Stop`, `pick`, `tree`, `terminate`, `running`, `Result` and `Outcome`.
- `internal/servers/find_test.go`: the wrapper helper and the stop integration test.
- `internal/servers/snapshot_test.go`: the tree and refusal tests.
- `internal/cli/servers.go`, `internal/cli/servers_test.go`, `internal/cli/root.go`: the command, the section and step changes, and the tests.
- `internal/agentsmd/readme.md`, `docs/design.md`, `docs/status.md`, `.mem/structure.md`: documentation.
- `.mem/specs/archive/stop_dev_servers_through_mem/`: the completed spec.
- `.mem/todos/detect_stop_dev_servers_windows.md`: the Windows follow-up, low priority.

## Notes

- **Test helpers must not block with `select {}`.** The Go runtime's deadlock detector kills a process whose only goroutine is blocked that way, even while it holds a listening socket. The helpers sleep instead.
- **Zombies.** The test reaps its wrapper the way a shell would. `running` still checks `ps` stat, because a killed child whose parent has not reaped it still answers signal 0.
- **The portless proxy was not touched.** A manual check of refusal against its pid (26990) was blocked by the permission classifier. The check was redone with a nonexistent pid, which was refused as expected.
- **gofmt flags `internal/checkpoint/checkpoint.go`** (last changed in 0cb39a3). That predates this work and was left alone.

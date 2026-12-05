---
created_at: "2026-12-05T11:07:48+02:00"
user: benjamin_van_heerden
spec: surface_stop_forgotten_dev_servers
---

# Work Log - Surface and stop forgotten dev servers

## Goal

Agent sessions start dev servers and leave them running; the user found about 28 at once with the CPU at 99%. mem now lists the project's running servers at onboard, log points and releases, so the agent raises them with the user and stops them with `kill` once the user agrees, without ever stopping a server the current work still needs.

## What Was Accomplished

### Detection: `internal/servers`

`servers.Find(ctx, roots)` works on macOS and Linux only and returns nil elsewhere, or when `lsof` or `ps` is missing or fails. It makes four best-effort calls, each with a 3-second timeout:

- `lsof -nP -iTCP -sTCP:LISTEN -a -u <uid> -F pn`: the user's listening sockets;
- `ps -A -o pid=,ppid=,etime=,%cpu=,comm=`: the process tree;
- `lsof -a -p <listeners and ancestors> -d cwd -F pn`: working directories;
- `lsof -a -p <servers> -iTCP -sTCP:ESTABLISHED -F pn` and `ps -o pid=,args=`: incoming connections and command lines.

The pure logic in `snapshot.go` is tested with fixture output:

- What is listed: listeners inside the roots. Agents (`claude`, `Claude`, `codex`, `cursor`, `Cursor`, `cursor-agent`) and mem's own ancestors are never listed.
- `stopTarget`: walks up from the listener while the parent works inside the roots and is not a shell, an agent or pid 1. For example, `bun run dev` rather than `next-server`.
- Owner:
  - this session: the nearest agent is mem's own;
  - another session (with `AgentPID`);
  - detached: the stop target's parent is pid 1;
  - other.
- `parseIncoming`: counts only established sockets whose local port is a listening port of the process, so a server's outgoing connections do not count.

Roots are resolved with `EvalSymlinks`, since lsof reports `/private/var`. `find_test.go` re-runs the test binary as a listener: it finds one inside a temp repository, ignores one outside it, and skips without lsof.

`git.Worktrees(ctx, root)` parses `git worktree list --porcelain` and falls back to `[root]`.

### Output and instructions: `internal/cli/servers.go`

- `projectServers` returns nil for folder projects. `findServers` is a package variable that non-parallel tests replace.
- `writeServers` prints 🖥️ DEV SERVERS: a table with PID, PORTS, RUNNING, CPU, IN USE, STARTED BY, COMMAND and STOP (`kill <pid>`). Other live sessions' servers are counted rather than listed, unless one has run a day or uses over 25% CPU. When nothing runs, it prints nothing.
- `serverSteps`, at onboard and `log new`:
  - keep this session's servers that are still needed, and say nothing about them;
  - ask about the rest;
  - say that a server with connections may be in use;
  - stop a server only once the user agrees, and never a shell, an agent or anything unlisted.
- `promotionSteps`, after `promote staging|production` and at the end of `deploy`:
  - stop this session's servers and detached ones without connections, without asking;
  - name the rest to the user.

### Docs

- `readme.md`: a "Dev servers" section, plus mentions in the onboard steps, Work logs and Branches and releases.
- `instructions.md`: a Working Guidelines sentence.
- `docs/design.md`, `docs/status.md` and `.mem/structure.md`.

`mem check` passes on macOS.

## Decisions

- **Scope is this project and its worktrees only.** Going machine-wide could stop unrelated work. Agent processes and mem's ancestors are excluded by name and ancestry.
- **The agent stops servers with `kill <pid>`.** There is no `mem servers stop` command. mem prints the command and never stops anything itself.
- **Moments:** onboard, `log new`, promotions and `deploy`. Hooks and the digest are left out, because they must stay fast and quiet.
- **Detached does not mean abandoned.** On 2026-12-04 the user's portless proxy (port 1355, started from EVH-Platform) was found detached and in use. So incoming connections are the sign of use, and at a release a detached server with connections is put to the user rather than stopped. The user chose to leave that proxy running.
- **Other live sessions' servers are left to those sessions.** They are named only when they have run for a day or use over 25% CPU, since an idle session may never reach a log point.
- **The stop target is the topmost wrapper inside the roots.** That way the whole tree goes, never a shell or an agent.

## Key Files Affected

- `internal/servers/servers.go`, `snapshot.go`, `snapshot_test.go`, `find_test.go` (new): detection and its tests.
- `internal/git/git.go`, `git_test.go`: `Worktrees`.
- `internal/cli/servers.go`, `servers_test.go` (new): the section, steps and their tests.
- `internal/cli/onboard.go`, `onboard_context.go`, `log.go`, `promote.go`, `deploy.go`: where the section and steps appear.
- `internal/agentsmd/readme.md`, `internal/agentsmd/instructions.md`, `docs/design.md`, `docs/status.md`, `.mem/structure.md`: documentation.
- `.mem/specs/archive/surface_stop_forgotten_dev_servers/`: the completed spec and its four tasks.

## Notes

- Claude Code's own listening ports showed up in early experiments. They are excluded by agent name, not by port.
- Claude desktop's preview servers may descend from the `Claude` app process rather than a session's `claude`. They then count as another session's, which is the safe side.
- Ubuntu CI runners ship `lsof`, so the integration test runs on Linux CI as well as macOS. It skips where `lsof` is missing.

---
title: Surface and stop forgotten dev servers
status: completed
assigned_to: benjamin_van_heerden
created_at: "2026-12-04T14:32:56+02:00"
updated_at: "2026-12-05T11:07:42+02:00"
completed_at: "2026-12-05T11:07:42+02:00"
---

## Overview

When several agent sessions work at once, each starts dev servers and never stops them. On 2026-12-03 the user found the CPU at 99% with about 28 dev servers running in the background without their knowledge.

mem will detect the servers that run from the project and its worktrees and work out whose each one is. Its output then makes the agent raise them with the user at the right moments: onboard, log points and promotions. The agent never stops a server arbitrarily. One that the current work still needs is kept and not even mentioned. Anything else is put to the user, and the agent stops it with `kill` once the user agrees. At a promotion, servers that are clearly safe to stop are stopped without asking.

This was checked on this Mac on 2026-12-04. One `lsof` call plus one `ps` call (about 45 ms) gives every listening process with its working directory. Its parent chain tells whose it is:

- a Claude session (an ancestor named `claude`);
- a `dev.sh` started by hand;
- detached (the parent chain ends at `launchd`).

One detached "orphan" turned out to be the user's **portless proxy** (`portless proxy start --port 1355`, started from EVH-Platform). It runs detached on purpose and was routing traffic to cpsa-ordering and EVH dev servers. So detached does not mean abandoned. Incoming connections are the signal that a server is in use.

## Goals

- At onboard, at each log point and at each promotion, the agent knows exactly which dev servers run from this project and its worktrees: port, age, CPU, command, whose they are and whether anything is connected to them.
- A server the current session started and still needs is never raised.
- Everything else is put to the user, with the facts. The agent stops it with `kill` only after the user agrees. At a promotion, servers that are clearly safe to stop are stopped without asking.
- Nothing outside this project and its worktrees is ever listed or stopped. Shells and agent processes are never stopped.

## Technical Approach

### Detection: new package `internal/servers`

`servers.Find(ctx, roots []string) ([]Server, error)` lists the user's processes that listen on a TCP port and whose working directory is inside one of `roots`.

- **Roots** are the repository toplevel plus every path from `git worktree list --porcelain`. The CLI computes them, and a helper in `internal/git` is fine for that. Worktrees under the toplevel, such as `.claude/worktrees/*`, are covered by it anyway.
- **macOS and Linux only.** On any other OS, or when `lsof` or `ps` is missing or fails, `Find` returns nothing and no error. mem then prints nothing about servers, so its output stays grounded in what it actually saw. Folder projects never call it.
- **Data, in three calls:**
  1. `lsof -nP -iTCP -sTCP:LISTEN -a -u <uid> -F pcn`: listening sockets, with pid and command.
  2. `lsof -nP -a -p <pid,…> -d cwd -iTCP -F pn`, or two separate calls if one is awkward: each pid's working directory, and its TCP sockets. Those give the **incoming connections**: established sockets whose *local* port is one of that process's listening ports. Outgoing connections, such as to Postgres or upstream servers, do not count.
  3. `ps -A -o pid=,ppid=,pgid=,etime=,%cpu=,comm=` once, to build the process tree. Parse `etime` (`[[dd-]hh:]mm:ss`) into a duration.
- **Excluded:**
  - agent processes, where the base name of `comm` is one of `claude`, `Claude`, `codex`, `cursor`, `Cursor`, `cursor-agent`;
  - any process that is an ancestor of mem itself.

  Claude Code's own listening ports were seen in practice and must not show up.
- **`Server` fields:**
  - `PID`, `Ports []int`, `Command` (from `ps`, shortened for display), `Age`, `CPU float64`, `Dir`, `Incoming int`;
  - `Owner`, one of `OwnerThisSession`, `OwnerOtherSession` (with `AgentPID`), `OwnerDetached` (the parent chain reaches pid 1 before any agent) or `OwnerOther` (started from a terminal or another program still running);
  - `Stop`: the pid to stop. Walk up from the listener while the parent's working directory is inside a root and the parent is neither a shell (`sh`, `bash`, `zsh`, `fish`, `dash`), an agent nor pid 1. The topmost such process is the one to stop, for example `bun run dev` rather than the `next-server` under it, so the whole tree goes.
- **"This session"** is the nearest agent ancestor of the mem process itself. When mem has no agent ancestor (run from a terminal or a test), no server is `OwnerThisSession`.
- **Testing.** Keep the parsing and tree logic pure: functions over the parsed `lsof` and `ps` text. That way they can be unit-tested with fixture output taken from the real shapes above, including the portless proxy and the `bun` → `node` → `next-server` chain. Add one integration test for macOS and Linux, skipped when `lsof` is missing. It starts a listening child process (re-executing the test binary in a helper mode, or a small Go program built in the test) with its working directory in a temp repository, and checks that `Find` reports it with its port. Cover a second child whose working directory is outside the roots, which must not appear.

### Rendering and instructions: `internal/cli/servers.go`

`writeServers(out, servers) bool` prints a `🖥️ DEV SERVERS` section: a table of PID, PORTS, STARTED (age), CPU, IN USE (incoming connections), WHOSE and COMMAND, plus `kill <Stop>` for each.

`serverSteps(servers, moment)` gives the instruction lines for each moment.

- **Onboard and log points:**
  - **This session's servers:** if the work in progress still needs one, keep it and say nothing. Otherwise, ask the user whether to stop it.
  - **Detached servers and servers started some other way:** tell the user about each, with its age, CPU and whether it is in use. Ask whether to stop it. Point out that one with incoming connections is in use, perhaps by a browser or a proxy, so stopping it may break something.
  - **Other live sessions' servers:** leave them, because that session settles them at its own log points. Name them to the user only when they are older than a day or above 25% CPU. Otherwise give a one-line count.
  - **Always:** stop a server only after the user agrees, using the `kill <pid>` mem printed. Never stop a shell or an agent process, and nothing outside this list.
- **Promotion** (`mem promote staging`, `mem promote production`, after a successful push, and `mem deploy` at its end):
  - A release does not need dev servers. Stop this session's servers and detached servers that have **no incoming connections** now with `kill`, without asking, and tell the user what was stopped.
  - List the rest (other live sessions', those in use, those started some other way) for the user to decide.
  - `mem deploy` prints the section and lines as plain output, since it has no agent instruction of its own today. Follow its existing style.
- **Where:**
  - Onboard: `writeContext` after 🧹 QUEUE, with the steps in `renderOnboardInstruction` near the queue steps.
  - `mem log new`: after the queue, with the steps after the queue steps and before the log-writing step.
  - The promote commands and deploy, as above.
  - Not in hooks or the digest, which must stay fast and quiet.

### Documentation, in the same commit as each behaviour

- `internal/agentsmd/readme.md` (the mem-guide memory): a short "Dev servers" passage, and mentions in the onboard steps, Work logs and Releases.
- `internal/agentsmd/instructions.md`: one sentence in Working Guidelines. Stop dev servers you no longer need; onboard, log points and promotions list the project's servers, and you stop others only with the user's agreement. Folder projects are unaffected.
- `docs/design.md`, `docs/status.md`, `.mem/structure.md`: the new package and where it is used.

## Success Criteria

- `servers.Find` on macOS and Linux reports a listening process whose working directory is inside the repository or a linked worktree, with its port, age, CPU, incoming-connection count, owner and stop pid. It does not report processes outside the roots, agent processes, or mem's own ancestors. On other OSes, or without `lsof`, it returns nothing and no error.
- Unit tests over fixture `lsof` and `ps` output cover:
  - owner classification (this session, another session, detached, other);
  - the stop pid walking up past `next-server` to `bun run dev` but never into a shell or an agent;
  - incoming-connection counting that ignores outgoing sockets.
- The integration test finds a real listener started in a temp repository and ignores one outside it (skipped without `lsof`).
- Onboard and `mem log new` print `🖥️ DEV SERVERS` with `kill <pid>` lines and the steps above, and print nothing when no server runs.
- `mem promote staging`, `mem promote production` and `mem deploy` print the section after the release. The instruction says to stop this session's servers and unused detached ones without asking and to list the rest.
- Folder projects never call `servers.Find`. `internal/cli/folder_test.go` still passes.
- `readme.md`, `instructions.md`, `docs/design.md`, `docs/status.md` and `.mem/structure.md` describe the behaviour as built.
- `mem check` passes on macOS. The Windows and Linux CI must pass too, so the Linux run either has `lsof` or skips the integration test.

## Notes

- Decided with the user on 2026-12-04:
  - scope is this project and its worktrees only, because going machine-wide could stop unrelated work;
  - the agent stops servers with `kill`, and there is no `mem servers stop` command;
  - onboard, log points and promotions are the moments;
  - at a promotion, dev servers can be stopped.

  The spec keeps two guards at promotion that the user should know about: a server with incoming connections, or one belonging to another live session, is listed rather than stopped, because it may be in use elsewhere (as the portless proxy was).
- Claude desktop's preview servers (`preview_start`) may descend from the Claude app process (`Claude`) rather than a session's `claude` process. They then count as another session's, which is the safe side.
- The portless proxy found on 2026-12-04 (pid 26990, port 1355, started from EVH-Platform) was left running pending the user's decision.

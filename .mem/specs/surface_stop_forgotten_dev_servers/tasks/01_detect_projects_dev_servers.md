---
title: Detect the project's dev servers
status: todo
created_at: "2026-12-04T14:33:46+02:00"
updated_at: "2026-12-04T14:33:46+02:00"
---

Implement 'Detection: new package internal/servers' from the spec: servers.Find(ctx, roots) via one lsof call for listening sockets, lsof for working directories and TCP sockets of those pids, and one ps call for the process tree; incoming connections (established sockets on a listening local port only); owner classification (this session = mem's nearest agent ancestor, another session, detached, other); the stop pid walking up within the roots past wrappers but never into shells, agents or pid 1; exclusion of agent processes and mem's ancestors; nothing and no error on other OSes or without lsof/ps. A git helper for the worktree roots. Pure parsing and tree functions unit-tested with fixture output (portless proxy, bun -> node -> next-server, Claude-owned ports, outgoing Postgres socket), and one macOS/Linux integration test with a real child listener in a temp repo and one outside it, skipped without lsof.

---
title: Detect the project's dev servers
status: completed
created_at: "2026-12-04T14:33:46+02:00"
updated_at: "2026-12-05T11:02:50+02:00"
completed_at: "2026-12-05T11:02:50+02:00"
---

Implement 'Detection: new package internal/servers' from the spec: servers.Find(ctx, roots) via one lsof call for listening sockets, lsof for working directories and TCP sockets of those pids, and one ps call for the process tree; incoming connections (established sockets on a listening local port only); owner classification (this session = mem's nearest agent ancestor, another session, detached, other); the stop pid walking up within the roots past wrappers but never into shells, agents or pid 1; exclusion of agent processes and mem's ancestors; nothing and no error on other OSes or without lsof/ps. A git helper for the worktree roots. Pure parsing and tree functions unit-tested with fixture output (portless proxy, bun -> node -> next-server, Claude-owned ports, outgoing Postgres socket), and one macOS/Linux integration test with a real child listener in a temp repo and one outside it, skipped without lsof.

## Completion Notes

New internal/servers: Find(ctx, roots) lists the user's listening processes working inside the roots via lsof (listening sockets, working directories of listeners and their ancestors, established sockets) and ps (tree with etime, %cpu, comm; args for display). snapshot.servers classifies owners (this session = mem's nearest agent ancestor, another session, detached when the stop target's parent is pid 1, other), excludes agents, mem's ancestors and processes outside the roots, and walks the stop target up past wrappers inside the roots but never into a shell, agent or pid 1. Incoming counts only established sockets on a listening local port. Returns nothing on other OSes or when lsof/ps fail. git.Worktrees lists the worktree roots. Signature returns []Server only (no error), since every failure means 'nothing found'. Verified with fixture tests built from this Mac's real output (portless proxy, bun/node/next-server chain, Claude's own port, Postgres outside the roots, outgoing database socket), a real-listener integration test inside and outside the roots (skipped without lsof), and TestWorktreesListsTheMainCheckoutAndLinkedOnes.

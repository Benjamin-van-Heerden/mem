---
title: Stop a server's tree in internal/servers
status: completed
created_at: "2026-12-05T14:53:04+02:00"
updated_at: "2026-12-05T15:24:48+02:00"
completed_at: "2026-12-05T15:24:48+02:00"
---

Add servers.Stop next to Find, sharing one snapshot-building function with it. Validate all requested pids against a fresh snapshot's servers() (listener PID or its Stop pid), all or nothing. Collect the Stop target plus every descendant by ppid before signalling; never a shell, agent, pid 1 or mem ancestor. Signal pids one by one (never a process group): SIGTERM, poll signal 0 every 100ms up to 5s, SIGKILL survivors; ESRCH means gone, EPERM or survivors mean not stopped. Return per server: pid, command, tree pids, outcome (stopped, force-stopped, not stopped). Other OSes: error, no signals. Tests: pure tree collection and refusal over fixtures; integration (skip without lsof) with a SIGTERM-ignoring wrapper and its listener grandchild in a temp repo both gone, and a listener outside the roots refused and still running. See the spec's Technical Approach.

## Completion Notes

servers.Stop next to Find, which now shares look() (snapshot plus enriched servers) with it. Stop validates every pid against a fresh snapshot (listener PID or its stop target), all or nothing, one target per tree; collects each stop target's descendants by ppid before signalling (agents, pid 1 and mem's ancestors left out; a shell under the target is part of the server); sends SIGTERM per pid (never a process group), polls every 100 ms for 5 s, then SIGKILL, and reports Stopped, ForceStopped or NotStopped with the pids still alive. Zombies count as gone via ps stat. Returns ErrUnsupported off macOS and Linux. Tests: tree and refusal over the ps fixture; an integration test with a SIGTERM-ignoring wrapper and its listener in a temp repository (both gone, ForceStopped) and a listener outside the roots refused in the same call and still running. go test ./internal/servers -count=5 passes; GOOS=windows go vet passes.

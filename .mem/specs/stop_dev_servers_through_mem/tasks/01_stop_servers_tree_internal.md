---
title: Stop a server's tree in internal/servers
status: todo
created_at: "2026-12-05T14:53:04+02:00"
updated_at: "2026-12-05T14:53:04+02:00"
---

Add servers.Stop next to Find, sharing one snapshot-building function with it. Validate all requested pids against a fresh snapshot's servers() (listener PID or its Stop pid), all or nothing. Collect the Stop target plus every descendant by ppid before signalling; never a shell, agent, pid 1 or mem ancestor. Signal pids one by one (never a process group): SIGTERM, poll signal 0 every 100ms up to 5s, SIGKILL survivors; ESRCH means gone, EPERM or survivors mean not stopped. Return per server: pid, command, tree pids, outcome (stopped, force-stopped, not stopped). Other OSes: error, no signals. Tests: pure tree collection and refusal over fixtures; integration (skip without lsof) with a SIGTERM-ignoring wrapper and its listener grandchild in a temp repo both gone, and a listener outside the roots refused and still running. See the spec's Technical Approach.

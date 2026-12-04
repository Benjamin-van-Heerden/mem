---
title: Raise dev servers at onboard and log points
status: todo
created_at: "2026-12-04T14:33:47+02:00"
updated_at: "2026-12-04T14:33:47+02:00"
---

Implement internal/cli/servers.go (writeServers table with kill lines; serverSteps for onboard and log points as worded in the spec: keep and stay silent about this session's servers still needed, ask about the rest, leave other live sessions' unless older than a day or above 25% CPU, never stop without the user's yes, never shells or agents). Onboard: section after 🧹 QUEUE and steps near the queue steps; mem log new: section after the queue and steps before the log-writing step. Folder projects skip it entirely. Tests through an injectable list of servers (do not rely on real processes in cli tests). Update the onboard and Work logs parts of internal/agentsmd/readme.md with a short Dev servers passage in the same commit.

---
title: Raise dev servers at onboard and log points
status: completed
created_at: "2026-12-04T14:33:47+02:00"
updated_at: "2026-12-05T11:04:25+02:00"
completed_at: "2026-12-05T11:04:25+02:00"
---

Implement internal/cli/servers.go (writeServers table with kill lines; serverSteps for onboard and log points as worded in the spec: keep and stay silent about this session's servers still needed, ask about the rest, leave other live sessions' unless older than a day or above 25% CPU, never stop without the user's yes, never shells or agents). Onboard: section after 🧹 QUEUE and steps near the queue steps; mem log new: section after the queue and steps before the log-writing step. Folder projects skip it entirely. Tests through an injectable list of servers (do not rely on real processes in cli tests). Update the onboard and Work logs parts of internal/agentsmd/readme.md with a short Dev servers passage in the same commit.

## Completion Notes

New internal/cli/servers.go: projectServers (git.Worktrees roots, skipped in folder projects) through the replaceable findServers; writeServers prints 🖥️ DEV SERVERS (PID, PORTS, RUNNING, CPU, IN USE, STARTED BY, COMMAND, STOP with kill <pid>) and counts other live sessions' servers under a day old and 25% CPU instead of listing them; serverSteps words the onboard and log-point steps (keep this session's needed servers silently, ask about the rest, say when a server with connections is in use, other sessions' named servers stopped only if the user wants, never without the user's yes, never shells or agents). Onboard writes it after 🧹 QUEUE with steps after the queue steps; log new likewise. readme.md gains a Dev servers section and mentions in onboard and Work logs. Verified with TestOnboardAndLogPointsListTheProjectsDevServers, TestQuietServersOfOtherSessionsAskForNothing (count only, nothing when none run) and TestFolderProjectsNeverLookForServers, plus the existing onboard, log and folder tests.

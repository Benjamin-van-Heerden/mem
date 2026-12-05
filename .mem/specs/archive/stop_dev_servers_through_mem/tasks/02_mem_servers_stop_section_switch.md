---
title: mem servers stop and the section switch, with docs
status: completed
created_at: "2026-12-05T14:53:04+02:00"
updated_at: "2026-12-05T15:27:22+02:00"
completed_at: "2026-12-05T15:27:22+02:00"
---

Add the servers command group with 'mem servers stop <pid>...' using a replaceable package variable for the stopper (like findServers); print a per-server report; non-zero exit on refused pids or failures; add 'servers' to notInFolder. In writeServers drop the STOP column and print one line under the table naming 'mem servers stop <pid>'. serverSteps: stop only once the user agrees, with mem servers stop, never another way. promotionSteps: give the exact 'mem servers stop <pids>' for the safe servers and tell the agent to report what it stopped. Update internal/cli/servers_test.go and add a command test with a fake stopper. Docs in the same commit: readme.md Dev servers and Branches and releases, docs/design.md, docs/status.md, .mem/structure.md. Do NOT add the command to internal/agentsmd/instructions.md. Run mem check.

## Completion Notes

mem servers stop <pid>... (new servers group, in notInFolder) calls the replaceable stopServers with the project's worktrees, prints 🛑 DEV SERVERS STOPPED with each server's processes and whether SIGKILL was needed, and fails on refused pids or servers still running. 🖥️ DEV SERVERS drops the STOP column and names mem servers stop <pid> in one line under the table; serverSteps say to stop only with that command once the user agrees; promotionSteps give the exact command with the safe pids. No kill remains in mem's output, and instructions.md does not mention the command. readme.md, docs/design.md, docs/status.md and .mem/structure.md describe it. Verified: focused cli tests (updated section and steps, a command test with a fake stopper), the dev build refusing a nonexistent pid in this repo, mem check, and go vet for Windows and Linux.

---
title: mem servers stop and the section switch, with docs
status: todo
created_at: "2026-12-05T14:53:04+02:00"
updated_at: "2026-12-05T14:53:04+02:00"
---

Add the servers command group with 'mem servers stop <pid>...' using a replaceable package variable for the stopper (like findServers); print a per-server report; non-zero exit on refused pids or failures; add 'servers' to notInFolder. In writeServers drop the STOP column and print one line under the table naming 'mem servers stop <pid>'. serverSteps: stop only once the user agrees, with mem servers stop, never another way. promotionSteps: give the exact 'mem servers stop <pids>' for the safe servers and tell the agent to report what it stopped. Update internal/cli/servers_test.go and add a command test with a fake stopper. Docs in the same commit: readme.md Dev servers and Branches and releases, docs/design.md, docs/status.md, .mem/structure.md. Do NOT add the command to internal/agentsmd/instructions.md. Run mem check.

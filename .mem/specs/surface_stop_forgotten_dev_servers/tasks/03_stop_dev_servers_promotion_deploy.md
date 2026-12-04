---
title: Stop dev servers at promotion and deploy
status: todo
created_at: "2026-12-04T14:33:47+02:00"
updated_at: "2026-12-04T14:33:47+02:00"
---

After a successful mem promote staging, mem promote production and at the end of mem deploy, print 🖥️ DEV SERVERS and the promotion steps from the spec: stop this session's servers and detached servers with no incoming connections now with kill, without asking, and tell the user; list the rest (other live sessions', in use, started some other way) for the user to decide. Tests through the same injectable server list. Update the Releases part of internal/agentsmd/readme.md in the same commit.

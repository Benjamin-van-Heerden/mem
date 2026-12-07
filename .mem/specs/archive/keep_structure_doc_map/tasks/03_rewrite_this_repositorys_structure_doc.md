---
title: Rewrite this repository's structure doc
status: completed
created_at: "2026-12-07T10:10:13+02:00"
updated_at: "2026-12-07T10:12:18+02:00"
completed_at: "2026-12-07T10:12:18+02:00"
---

Rewrite .mem/structure.md to the new template from the code and docs/design.md: Key Modules two to four lines per package, Data Flow as arrow chains, Common Changes with the routes the spec lists (command, managed instructions, guide, config key, onboard output, work record field, folder behaviour). Fix: mem promote staging runs the full suite through mem check; CI on test (Ubuntu, macOS, Windows) blocks nothing and releases do not wait for it. About 10-15 KB, no line over about 600 characters. Then mem check.

## Completion Notes

Rewrote .mem/structure.md to the new template from the code and docs: 37.6 KB to 13.9 KB, no line over 600 characters. Key Modules are two to four lines per package, Data Flow is arrow chains, and a new Common Changes section routes commands, onboard output, managed instructions, the guide, config keys, record fields, hooks, folder-project work and release behaviour to their files. Fixed the stale facts: mem check (and mem promote staging) runs the full suite; CI on test blocks nothing and releases do not wait for it. Names checked against the code (root.go, onboard.go, onboard_context.go, project.go, patches.go, output.go).

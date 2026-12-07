---
title: Rewrite this repository's structure doc
status: todo
created_at: "2026-12-07T10:10:13+02:00"
updated_at: "2026-12-07T10:10:13+02:00"
---

Rewrite .mem/structure.md to the new template from the code and docs/design.md: Key Modules two to four lines per package, Data Flow as arrow chains, Common Changes with the routes the spec lists (command, managed instructions, guide, config key, onboard output, work record field, folder behaviour). Fix: mem promote staging runs the full suite through mem check; CI on test (Ubuntu, macOS, Windows) blocks nothing and releases do not wait for it. About 10-15 KB, no line over about 600 characters. Then mem check.

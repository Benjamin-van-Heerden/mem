---
title: 'Schema 5: critical todo to reshape existing structure docs'
status: completed
created_at: "2026-12-07T10:12:54+02:00"
updated_at: "2026-12-07T10:15:15+02:00"
completed_at: "2026-12-07T10:15:15+02:00"
---

Bump project.Schema to 5 and add patches[4] = reshapeStructureDoc in internal/project/patches.go: in Git projects whose .mem/structure.md exists and lacks a '## Common Changes' heading, write .mem/todos/reshape_structure_doc.md (priority: critical, self-contained requirements: map not manual, two to four lines per module, arrow-chain flows, Common Changes after Data Flow, behaviour and history left to code and docs, stale facts checked; rewrite from the code, show the user, commit with the todo's deletion; see .mem/README.md) and return its path; skip folder projects, missing docs, docs with Common Changes, an existing todo. Tests: onboard upgrade of a schema 4 project leads with the critical todo and it reaches a teammate; no todo without a doc, with Common Changes, or in a folder project. Update tests pinning schema 4. Docs: readme.md structure doc section and config example schema, docs/status.md.

## Completion Notes

Schema 5: patches[4] reshapeStructureDoc writes the critical reshape_structure_doc todo (self-contained requirements: map not manual, two to four lines per module, arrow-chain flows, Common Changes after Data Flow, behaviour and history left to code, stale facts checked; rewrite from the code, show the user, commit with the todo's deletion) in Git projects whose .mem/structure.md exists without a Common Changes heading; folder projects, missing docs, new-shape docs and an existing todo are skipped. Onboard publishes it with the upgrade. Tests: a schema 4 project with an old doc leads onboard with the critical todo and it reaches a teammate; no todo without a doc, with Common Changes, or in a folder project; schema pins moved to 5. Docs: readme.md (config example schema 5, structure doc section), docs/status.md, docs/design.md. mem check passes.

---
title: Template and structure-command guidance
status: completed
created_at: "2026-12-07T10:10:13+02:00"
updated_at: "2026-12-07T10:10:55+02:00"
completed_at: "2026-12-07T10:10:55+02:00"
---

In internal/structure/structure.go rewrite the Git Template placeholders: Key Modules (purpose, files to start from, dependencies, two to four lines; main types/functions only where they are the way in; behaviour, edge cases and history left to code and docs), Data Flow (short arrow chains), and a new Common Changes section after Data Flow (typical changes, files to touch, what must change with them). FolderTemplate unchanged. In internal/cli/structure.go replace the creation step 3's 'well under 5000 words' with that level of detail, and the update step 3 with: update only affected sections at the same level, replace rather than append, entries a few lines, add a Common Changes route when a new kind of change appears. Update tests asserting this text. See the spec.

## Completion Notes

Template: Key Modules asks for two to four lines per module (purpose, files to start from, dependencies; main names only where they are the way in; a map, not a manual), Data Flow for short arrow chains, Directory Layout for one short note per directory, and a new Common Changes section after Data Flow routes typical changes to their files. FolderTemplate unchanged. mem structure's creation step states that level instead of 'well under 5000 words'; its update step says to replace rather than append, keep entries to a few lines and add Common Changes routes. Verified with go test ./internal/structure and by running the dev build's mem structure in a throwaway repository.

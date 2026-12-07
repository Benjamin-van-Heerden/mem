---
created_at: "2026-12-07T10:15:30+02:00"
user: benjamin_van_heerden
spec: keep_structure_doc_map
---

# Work Log - v0.18.1, read output in full, structure doc as a map

## Goal

Release `mem servers stop` as v0.18.1 and fix the Windows test run. Make agents read mem's output in full. Keep the structure doc a map rather than a function-level change log, both in mem's guidance and in this repository, and have existing projects migrate.

## What Was Accomplished

### v0.18.1 and the Windows test run

- Released v0.18.1 (`mem servers stop`). The first attempt failed only because the auto-mode classifier gave no verdict, and the retry went through. `mem update` needed a few retries while GitHub's latest-release redirect lagged.
- Windows CI had failed since v0.18.0. `internal/servers/snapshot.go` compared lsof's `/` paths using `filepath`, which uses `\` on Windows. It now uses `path`, since lsof and ps output is always slash-separated. The fix was promoted to staging (c99bf66), and Windows, Ubuntu and macOS CI passed.

### Read mem's output in full

`instructions.md` and `instructions_folder.md` (Getting Started) now say: "Read their output in full and never cut it with `tail`, `head` or `grep`: an instruction refers to the sections above it."

This came from another project's session, which piped `mem task complete` through `tail -5`. That cut off the ⚠️ items it was told to report, the commit result and the next task. Its `go test | tail -3 && mem task complete` also ignored the test status, because without `pipefail` the `&&` sees `tail`'s exit code.

### Structure doc as a map (spec keep_structure_doc_map)

- **Template** (`internal/structure/structure.go`):
  - Key Modules asks for two to four lines per module (purpose, files to start from, dependencies), and says a map, not a manual.
  - Data Flow asks for arrow chains.
  - A new Common Changes section after Data Flow routes typical changes to their files.
  - `FolderTemplate` is unchanged.
- **`mem structure` instructions** (`internal/cli/structure.go`): creation states that level instead of "well under 5000 words". Updates replace rather than append, keep entries to a few lines, and add Common Changes routes.
- **Managed instructions and guide:**
  - `instructions.md` Codebase Structure: "Keep it a map: a few lines per module, replacing rather than appending, with details left to the code."
  - `readme.md` describes the shape and the schema 5 todo, and its config example now shows `schema = 5`.
- **This repository's doc:** rewritten from 37.6 KB to 13.9 KB, with no line over 600 characters. It has Common Changes routes for:
  - commands, onboard output, managed instructions and the guide;
  - config keys and record fields;
  - hooks, folder-project work and release behaviour.

  The stale CI facts are fixed: `mem check` runs the full suite, and CI blocks nothing.
- **Schema 5 migration** (`internal/project/patches.go`, `reshapeStructureDoc`): writes a critical, self-contained `reshape_structure_doc` todo in Git projects whose `.mem/structure.md` lacks a `## Common Changes` heading. It skips folder projects, projects without a doc, docs already in the new shape, and an existing todo. Onboard publishes it with the upgrade.
- **Tests:**
  - the upgrade of a schema 4 project leads onboard with the critical todo, and the todo reaches a teammate;
  - no todo without a doc, with Common Changes, or in a folder project;
  - the schema pins in the log and upgrade tests moved to 5.
- `docs/design.md` and `docs/status.md` are updated. `mem check` passes.

## Decisions

- **The instruction to read output in full goes in AGENTS.md** rather than inlining the ⚠️ text into instruction lines. Every mem instruction depends on the sections above it, and the output is small (sync 8 lines; onboard 49 lines plus a context file). The user agreed to keep it.
- **No size guard on the structure doc** (the user). The template and the update rule set the level of detail instead.
- **Existing projects migrate through a schema 5 critical todo** (the user), following the schema 3 runnables precedent. The todo's own text carries the requirements, since agents act on it in other projects. A doc with a Common Changes heading counts as already reshaped, which also keeps this repository from getting the todo.

## Key Files Affected

- `internal/servers/snapshot.go`: slash-separated paths.
- `internal/agentsmd/instructions.md`, `instructions_folder.md`: read output in full; keep the structure doc a map.
- `internal/agentsmd/readme.md`: the structure doc's shape and the schema 5 todo, plus the config example schema.
- `internal/structure/structure.go`: template placeholders and Common Changes.
- `internal/cli/structure.go`: creation and update instructions.
- `internal/project/patches.go`, `internal/project/project.go`: `reshapeStructureDoc`, with `Schema` set to 5.
- `internal/cli/schema_upgrade_test.go`, `internal/cli/log_test.go`: migration tests and schema pins.
- `.mem/structure.md`: rewritten.
- `docs/design.md`, `docs/status.md`.
- `.mem/specs/archive/keep_structure_doc_map/`: the completed spec.

## Notes

- **A raw-string pitfall.** The Go template is a raw string literal, so backticks inside a placeholder end it. The arrow-chain example is written without backticks.
- **The schema 5 patch has not run anywhere real yet.** It ships with the next release, and this repository's own config is still schema 4. Its doc has Common Changes, so its upgrade will record no todo.
- **This session broke the new rule once:** it piped `mem log new` through `grep`. The log steps were the familiar ones and were all followed.

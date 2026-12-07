---
title: Keep the structure doc a map
status: completed
assigned_to: benjamin_van_heerden
created_at: "2026-12-07T10:10:13+02:00"
updated_at: "2026-12-07T10:15:23+02:00"
completed_at: "2026-12-07T10:15:23+02:00"
---

## Overview

`.mem/structure.md` is the most useful part of onboard: it shows a fresh session where things live, so it does not spend its first tool calls searching. In this repository it has drifted from a map into a change log:

- It is 131 lines but 37.6 KB, about 9k tokens and three quarters of the onboard context.
- The Onboard flow is one 3,271-character line. The `internal/cli` and `internal/templates` entries are about 2,000 characters each, listing helper functions, flags and edge cases that belong in the code and `docs/design.md`.
- It holds stale facts. It says Windows CI "is the only regular run of the full suite", although `mem promote staging` runs `mem check`. It says to wait for CI on `test` before `mem promote production`, the opposite of how mem is released.

The cause is in mem. The template and its instructions ask for function names and say "keep it current … update the affected sections", but never say at what level. So each change appends a sentence and nothing is ever taken out.

This spec gives the doc an explicit level of detail in the template, the creation and update instructions, the managed instructions and the guide. It adds a Common Changes section that routes typical tasks to files. It rewrites this repository's doc to that shape. The user decided on 2026-12-07 that there is no size guard: no warning or check on the doc's length.

## Goals

- The template, and every instruction that writes or updates the doc, says it is a map, not a manual. Each module gets a few lines (purpose, files to start from, dependencies). Flows are short arrow chains. Behaviour, edge cases and history stay in the code and docs.
- Git projects' template has a Common Changes section, which routes typical tasks to the files they touch.
- Updates keep the level of detail: replace rather than append, and drop what the code already says.
- This repository's `.mem/structure.md` follows the new shape, at roughly 10–15 KB, with the stale facts fixed.
- Existing Git projects are migrated: their next onboard records a critical todo to reshape their structure doc to the new requirements.

## Technical Approach

### Template: `internal/structure/structure.go`

Rewrite the placeholders of `Template`, the Git-project template, and keep its section order. Add Common Changes after Data Flow.

- **Key Modules:** "For each significant module: what it is for, the files to start from, and what it depends on or what depends on it, in two to four lines. Name the main types or functions only where they are the way in. Leave behaviour, edge cases and history to the code and docs."
- **Data Flow:** "The main paths through the system as short arrow chains (`a → b → c`), one line or a few short bullets each. Not every branch or edge case."
- **Common Changes** (new): "Typical changes and where they happen: for each, the files to touch and anything that must change with them (registration, docs, tests). For example: add a command → … . Only routes confirmed from the code and the project's conventions."
- In the other placeholders, add "briefly" or "the main ones" where they invite inventories (Directory Layout already says "Do not list every file").

`FolderTemplate` is unchanged. It already asks for patterns rather than an inventory, and Where Things Go plays the role of Common Changes there.

### Instructions that write the doc: `internal/cli/structure.go`

- **Creation (Git):** replace step 3's "keep it well under 5000 words" with the level of detail: a map, not a manual; a few lines per module; arrow chains for flows; behaviour and history left to the code and docs. Keep "Use actual paths, module, command and function names", narrowed to "the names to start from".
- **Update (drift):** replace step 3 with: "Update only the sections these changes affect, at the same level as the rest: replace what changed rather than adding to it, keep each entry to a few lines, and leave behaviour and edge cases to the code. Add a Common Changes route when these changes create a new kind of change. Leave unaffected sections alone."

### Managed instructions and the guide

- **`internal/agentsmd/instructions.md`, Codebase Structure:** after "update the affected sections and commit them with the work", add a sentence. "Keep it a map: a few lines per module, replacing rather than appending, with details left to the code."
- **`internal/agentsmd/instructions_folder.md`:** no change. Folder docs are patterns already, and nothing measures their drift.
- **`internal/agentsmd/readme.md`, The structure doc:** describe the shape (a map at a fixed level of detail, including Common Changes) and how updates keep it there. Its section list gains "common changes".

### This repository's `.mem/structure.md`

Rewrite it to the new shape. Work from the code and `docs/design.md`, not from the current text alone.

- **Key Modules:** two to four lines per package, with the main entry points named. Flows go in Data Flow as arrow chains.
- **Common Changes:** at least these routes:
  - adding or changing a command (`internal/cli/<name>.go`, registration in `root.go`, `notInFolder` when it needs Git, `readme.md`, tests);
  - changing the managed instructions (`instructions.md`/`instructions_folder.md`; never `AGENTS.md`);
  - changing the guide (`readme.md`, same commit);
  - adding a config key (`internal/project`, `readme.md`);
  - changing onboard output (`onboard_context.go` sections, `onboard.go` instruction);
  - adding a work record field (`internal/work`);
  - folder-project behaviour (`folder.go`, `folder_test.go`).
- **Facts to fix:**
  - `mem promote staging` runs the full suite through `mem check`;
  - CI on `test` (Ubuntu, macOS, Windows) runs beside the release and blocks nothing; releases do not wait for it.
- **Size:** about 10–15 KB. That is a target for this rewrite, not a rule mem checks.

### Migrating existing projects: schema 5

Added on 2026-12-07 at the user's request. Every other project's agent must reshape its doc. mem already handles a change like this with a schema patch that records a critical todo: the schema 3 runnables review is the precedent. Onboard leads with open critical todos.

- `project.Schema` becomes 5. `patches[4]` is `reshapeStructureDoc` in `internal/project/patches.go`.
- The patch writes `.mem/todos/reshape_structure_doc.md` with `priority: critical` and returns its path, so onboard publishes it as it does the runnables todo. It skips when:
  - the project is a folder project, whose template did not change;
  - `.mem/structure.md` is missing, in which case `mem structure` creates the new template;
  - the doc already has a `## Common Changes` heading, as this repository's does;
  - the todo file already exists.
- The todo is self-contained, since an agent acts on it in another project. It says what changed and gives the requirements:
  - a map, not a manual;
  - two to four lines per module, naming the files and names to start from;
  - Data Flow as arrow chains;
  - a Common Changes section after Data Flow, routing typical changes to the files they touch and what must change with them;
  - behaviour, edge cases and history left to the code and docs;
  - stale facts checked against the code.

  It tells the agent to rewrite the doc from the code, show the user, commit the doc with the todo's deletion, and points to `.mem/README.md`'s structure doc section.
- Tests:
  - a CLI test where onboard upgrades a schema 4 project with an old-style doc, leads with the critical todo, and the todo reaches a teammate;
  - a project without a doc, or with a Common Changes heading, gets no todo;
  - a folder project gets none.

  Update the tests that pin `schema = 4` and "Upgraded the project format to schema 4.".
- Docs:
  - `readme.md`'s structure doc section: upgraded projects get the todo;
  - the config example's schema number;
  - `docs/status.md`;
  - `.mem/structure.md` only if a route changes.

### Tests

- `internal/structure`: if a test pins the template's sections, extend it with Common Changes.
- `internal/cli`: the structure-command tests that assert instruction text follow the new wording, and still check that creation writes the template and that an update lists the changes.
- `internal/agentsmd` tests pass.

## Success Criteria

- `Template` has a Common Changes section after Data Flow. Its Key Modules and Data Flow placeholders state the level: a few lines per module, arrow chains for flows, behaviour and history left to the code and docs. `FolderTemplate` is unchanged.
- The creation instruction states the same level instead of "well under 5000 words". The update instruction says to replace rather than append, to keep entries to a few lines, and to add Common Changes routes when needed.
- `instructions.md` (Codebase Structure) says to keep the doc a map, replacing rather than appending. `instructions_folder.md` is unchanged.
- `readme.md` describes the doc's shape, including Common Changes.
- This repository's `.mem/structure.md`:
  - follows the template's sections, including Common Changes with the routes listed above;
  - has no line over about 600 characters;
  - is about 10–15 KB;
  - states the CI and `mem check` facts correctly.
- Onboard of a schema 4 Git project whose structure doc lacks `## Common Changes` upgrades it to schema 5 and records the critical `reshape_structure_doc` todo, published with the upgrade. Folder projects, projects without a doc, and docs that already have Common Changes get none.
- No size check or warning is added anywhere.
- Focused tests pass, and `mem check` passes.

## Notes

- Decided with the user on 2026-12-07: keep the doc, and improve its shape and contents as above, with no size guard.
- Existing projects' docs are not rewritten by mem itself. The schema 5 patch records a critical todo, and each project's agent reshapes its doc from its own code (the user, 2026-12-07).
- The rule from 2026-12-07 still applies: agents read mem's output, including the onboard context file, in full. This spec cuts what there is to read rather than letting agents skip it.

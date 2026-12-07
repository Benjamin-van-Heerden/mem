---
created_at: "2026-12-07T10:24:58+02:00"
user: benjamin_van_heerden
---

# Work Log - Release v0.19.0 and the first schema 5 upgrade

## Goal

Release the structure-doc work and the read-output-in-full instruction as v0.19.0, and check that the schema 5 upgrade behaves on a real project.

## What Was Accomplished

### Release v0.19.0

- `mem promote staging`: the checks passed and staging moved to f3e1a52.
- `mem promote production --version v0.19.0`: the draft was rewritten as a user-facing summary covering the structure doc as a map, the schema 5 migration, reading mem's output in full and the Windows path fix. The user confirmed, then `--confirm` tagged and pushed.
- The release workflow succeeded, and `mem update` installed v0.19.0 on the first try.
- CI on f3e1a52 passed on Ubuntu, macOS and Windows.

### First schema 5 upgrade

`mem onboard` with v0.19.0 upgraded this repository to schema 5, refreshed `AGENTS.md` and `.mem/README.md`, and committed them as "Update mem project files" (693fb65). It recorded no `reshape_structure_doc` todo, as intended, since this repository's doc already has a Common Changes section.

The onboard context file is now 27.8 KB (330 lines), down from about 51 KB before the structure doc rewrite. It was read in full.

## Key Files Affected

- `.mem/config.toml`: `schema = 5`, from the onboard upgrade.
- `AGENTS.md`, `.mem/README.md`: refreshed by onboard from v0.19.0.

## Notes

- **The rule was broken once more:** this session cut `mem promote staging` output with `tail` right after adding the rule against it. Promotion output was read in full from then on.

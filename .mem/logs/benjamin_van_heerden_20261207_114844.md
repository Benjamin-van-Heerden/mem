---
created_at: "2026-12-07T11:48:44+02:00"
user: benjamin_van_heerden
commits: [635cfd4]
---

# Work Log - Init commits and pushes its setup; v0.19.1

## Goal

Fix a confusing first onboard in a new project (eu-compliance-tools, right after `mem init --template go-web`): it printed "Uncommitted changes: no" directly above "⚠️ Uncommitted changes span 79 code file(s) and 5214 line(s)". Release the fix as v0.19.1.

## What Was Accomplished

### Diagnosis

Reproduced in a scratch repository with `dist/mem-dev` and the local mem-templates library. Three causes:

- `mem init` committed nothing. Its instruction asked the agent to show the user the files, then commit and push them. When the user runs init in a terminal, that instruction reaches no agent, so the first onboard found all 114 setup files untracked.
- `inspect` in `internal/converge` set `Dirty` from `git status --porcelain --untracked-files=no`, while the size nudge uses `structure.Diff`, which counts untracked files.
- The 79 "code files" were mostly the go-web starter app in `.agents/skills/go-web-setup/files/`. Once the setup is committed they no longer count, so `structure.Relevant` was left unchanged.

### Init commits its setup

`commitSetup` in `internal/cli/init.go` runs after the template sync:

- It commits what init wrote on the development branch as "Set up mem" and pushes through `git.CommitPaths`. That covers the config, the guides, `AGENTS.md`, `.gitignore`, the three agent hook files, a removed tracked `CLAUDE.md` link, the template items (`synced.Paths`) and `.mem/setup.md`.
- It leaves out:
  - files that already had uncommitted edits, from `uncommittedFiles` taken right after the branches are set up; a skill directory counts as edited when any file under it was;
  - files `.gitignore` keeps out of Git (`settingsIgnored`).
- When the checkout is not on the development branch, or the commit fails, it commits nothing and prints a ⚠️ line.
- The instruction step "Show the user these files… Commit them" is gone, along with `templateNote`. A step asking the agent to tell the user what init left uncommitted, and to commit it on the development branch, appears only when something was left out.
- The work-log count needs no change: `checkpoint` already ends the count at the commit that adds `.mem/config.toml`.

Verified with `init --template go-web` in a scratch repository: the output ends with `Committed "Set up mem" on dev and pushed it`, `git status` is empty, and the first onboard says "Uncommitted changes: no" with no nudge.

### Onboard counts untracked files

`inspect` now reads `git status --porcelain` once. Changes to tracked files set `Dirty` (still the only thing that blocks a rebase), and `??` lines set the new `Report.Untracked`. `renderReport` prints "Uncommitted changes: yes" when either is set.

### Tests and docs

- `TestInitCommitsAndPushesItsSetupExceptFilesWithEdits` covers two cases:
  - a clean repository: committed, pushed, nothing left over, and onboard counts a new untracked file;
  - a tracked `AGENTS.md` with an uncommitted edit: left out of the commit, keeps both the edit and the mem block, and is named in the instruction.
- The `sharedProject`, `templateProject` and `singleBranchProject` helpers no longer commit init's files by hand.
- `readme.md`, `docs/design.md`, `docs/status.md` and the structure doc's Data Flow (a new Init chain) describe the setup commit.

### Release v0.19.1

- `mem promote staging` passed the checks (vet, and the full suite in 1m11s).
- The production notes were rewritten as a user-facing summary, and the user confirmed them before `--confirm`.
- The Release workflow succeeded with 7 assets, and `mem update` installed v0.19.1 on the first try.
- CI on 3a14e67 had already passed on Ubuntu, macOS and Windows.

## Decisions

- **Init commits and pushes its own setup** (the user). Onboard should not catch up afterwards. Init already pushes branches, and onboard already publishes mem's project files without review. Often the user runs init themselves, so the instruction asking an agent to show the files and commit them is gone.
- **`mem import agent-core` still leaves everything uncommitted.** Its steps have the user review the converted records and remove `.agent_core/` before committing, so that is a review step for real.
- **The rebase check still looks only at tracked changes.** Untracked files only change what onboard reports.

## Key Files Affected

- `internal/cli/init.go`: `commitSetup`, `setupCommit`, the conditional instruction step.
- `internal/converge/converge.go`: `Report.Untracked`, a single status read.
- `internal/cli/onboard.go`: the "Uncommitted changes" line.
- `internal/cli/init_test.go`: the new test.
- `internal/cli/log_test.go`, `internal/cli/single_branch_test.go`, `internal/cli/template_test.go`: helpers without the manual setup commit.
- `internal/agentsmd/readme.md`, `docs/design.md`, `docs/status.md`, `.mem/structure.md`.

## Notes

- `gofmt -l` flags `internal/checkpoint/checkpoint.go`: the field alignment in `type commit` was already off before this work. It was left alone.

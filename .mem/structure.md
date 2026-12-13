# Codebase and Structure

## Overview

mem is a single Go command-line executable (`cmd/mem`) that builds context for coding agents and keeps work records, in a Git repository or, in folder mode, a plain folder without Git. A managed project holds its state as plain files: `.mem/` (config, structure doc, docs, runnables, specs, todos, logs) and a managed block in `AGENTS.md`. mem shells out to `git` for every repository operation and has no database or server. `docs/design.md` describes the design in detail and `docs/status.md` what is implemented.

## Tech Stack

- Go 1.27.1 (`go.mod`, `mise.toml`)
- `github.com/spf13/cobra` for the command tree
- `github.com/pelletier/go-toml/v2` for `.mem/config.toml`
- `go.yaml.in/yaml/v3` for Markdown frontmatter in work records
- The `git` CLI, through `internal/git`
- GoReleaser (`.goreleaser.yaml`) and GitHub Actions (`.github/workflows/`) for CI and releases

## Directory Layout

```text
cmd/mem/main.go          entry point: cli.New() with an interrupt-aware context
internal/
  cli/                   every command, and all stdout and agent instructions
  agentsmd/              the managed block and memories in AGENTS.md; sources of the embedded guides
    instructions.md      managed block for Git projects (instructions_folder.md for folder projects)
    readme.md            source of .mem/README.md, the guide to mem in a project
    install.md           source of .mem/install.md
  project/               .mem/config.toml, project loading, schema upgrades
  git/                   wrapper around the git executable
  converge/              sync with the remote, feature branches following development, drift nudges
  work/                  specs, tasks, todos and logs as Markdown with YAML frontmatter
  structure/             the structure doc template, its drift, the file tree
  checkpoint/            work since the last log or completed task, for nudges and log coverage
  release/               promotion planning and execution, release notes, release status
  github/                GitHub REST calls for promotion pull requests
  templates/             template library: clone, item sync, change notes, setup, promote
  hooks/                 Git hook install and branch protection checks
  agenthooks/            mem's entries in Claude Code, Codex and Cursor hook files
  servers/               finding and stopping the project's dev servers (macOS and Linux)
  runnables/             runs [runnables] commands for onboard
  shell/                 runs configured command lines (sh, or cmd on Windows) and stops their process trees
  selfupdate/            latest-release check and verified binary replacement
  importer/              conversion from the Python harness (.agent_core/)
  output/                heading, section and instruction formatting
  gittest/               test main: one HOME per test binary, Git maintenance off
  buildinfo/             version and commit, from ldflags or module info
docs/                    design.md (design), status.md (implemented vs planned)
old/                     gitignored legacy Python harness, reference only
.mem/                    this repository's own mem state
dist/                    gitignored local builds, e.g. dist/mem-dev
```

## Key Modules

- **`internal/cli`**: every command, one file per command or group (`onboard*.go`, `sync.go`, `spec.go`, `task.go`, `todo.go`, `log.go`, `promote.go`, `deploy.go`, `template*.go`, `servers.go`, `hook.go`, `folder.go`, …). `root.go` builds the tree (`New`), refuses Git-only commands in folder projects (`notInFolder`) and holds shared helpers (`publish`, `table`). All stdout lives here. Depends on every other package; only `cmd/mem` depends on it.
- **`internal/project`**: `Config` and its sections (`project.go`), `Load` (Git toplevel, or a folder project's `.mem/config.toml`), `Project.Path`/`Rel`, `UnknownSettings` (config tables and keys mem does not read, flagged at onboard and before the checks). `patches.go` has `Schema` and `Upgrade`, the per-schema migrations onboard applies.
- **`internal/agentsmd`**: installs and refreshes the managed block (`Install`, `Refresh`) from the embedded `instructions.md`, a `text/template` rendered per `Kind` (staged, single-branch, folder). Memory CRUD over the `<memories>` block. `Guides` writes `.mem/README.md` and `.mem/install.md`.
- **`internal/git`**: `Run`/`RunEnv` (non-interactive, marked `MEM_GIT=1` for the post-commit hook), branch and worktree queries, `CommitPaths` (commit named paths, then push), `Push` with typed errors (`ErrPush`, `ErrRemoteAhead`).
- **`internal/converge`**: `Sync` (fetch, fast-forward or rebase unpushed work; on a feature branch, `followDevelopment` in `branch.go`, which also publishes a rebase resolved by hand, `rebasedByHand`; a branch cut from staging, production or the base is not one, `startedFrom`; a rewritten upstream is found with `dropped`), `Push` (never a guarded branch) and `Local` (cached refs only). Each returns a `Report` with what was done and the ⚠️ nudges; `Sync` changes nothing while a rebase, merge or cherry-pick is in progress (`inProgress`).
- **`internal/work`**: record types and their files: `spec.go`, `task.go`, `todo.go` (priority, review and computed escalation), `log.go`. `markdown.go` reads and writes frontmatter (repairing a hand-edited value that lacks quotes), resolves references by slug or title, and lists unreadable record files, which the listings leave out. `changes.go` describes record changes between two revisions for 📥 INCOMING.
- **`internal/structure`**: `Template` and `FolderTemplate`, drift (`Measure`, `ChangesSince`, stale past 5 files or 1,000 lines), `Relevant` (what counts as code, also for work-log nudges) and `Tree` (cut by depth when long). `Diff` counts a moved file as one line and a binary or data file as none.
- **`internal/checkpoint`**: `Since` finds the work since the user's last checkpoint (work log, completed task or spec). Its `Level` drives the work-log nudges in hooks and the digest. `Cover` lists what a new log covers: everything since the last log. `covered.go` remembers what a checkpoint left uncommitted, so it counts again only once it grows.
- **`internal/release`**: `Prepare` and `Execute` for promotions (atomic push, annotated tag for production), `notes.go` for release-note drafts, `CurrentStatus` for onboard's 🚀 RELEASES.
- **`internal/templates`**: `library.go` (open a library clone and refresh it to its remote, or mark it stale; list templates and items), `sync.go` (reconcile a project's items against `.mem/templates.lock`), `changes.go` (change notes), `setup.go` (`.mem/setup.md`), `promote.go`.
- **`internal/hooks`**: installs the Git hooks (`pre-push`/`pre-commit` when `protect` is on, `post-commit` always) and implements the protection checks, which judge a push by where it goes. Hooks in a `core.hooksPath` shared with other repositories are never removed.
- **`internal/agenthooks`**: `SyncClaude`, `SyncCodex`, `SyncCursor` keep mem's entries in `.claude/settings.json`, `.codex/hooks.json` and `.cursor/hooks.json`, leaving other keys in order and other handlers that shared a group with mem's command in a group of their own. `Check` says, without writing, whether the files can take mem's entries; `init` asks before it creates branches. Released Codex entries must not change, since Codex approves them by hash.
- **`internal/servers`**: `Find` lists the user's processes listening on TCP from the project's roots, with owner and stop target. `Stop` stops a listed server's whole tree, which never reaches up into a shell, a multiplexer, an agent or mem's own ancestors (`stopTarget`). The process logic in `snapshot.go` is pure and tested on fixture `lsof`/`ps` output.
- **`internal/selfupdate`**, **`internal/runnables`**, **`internal/shell`**, **`internal/importer`**, **`internal/github`**, **`internal/output`**: small, single-purpose packages as named in the layout above.

## Data Flow

- **Init** (`cli/init.go`): `ensureBranches` (or `ensureSingleBranch`) → config, `AGENTS.md`, guides, `.gitignore`, agent and Git hooks → `templates.Sync` and `.mem/setup.md` → `commitSetup` ("Set up mem" on development, pushed; files with earlier edits left out).
- **Onboard** (`cli/onboard.go`): `autoUpdate` → load project → leave a guarded or deleted branch (`onboard_branch.go`) → `converge.Sync` → `applyUpdates` (schema upgrade, managed block, guides, ⚠️ for ignore rules that hide `.mem/` records from `ignored_records.go`, agent hooks, Git hooks; `onboard_updates.go`) → `syncTemplates` → `writeContext` (`onboard_context.go`: structure doc, docs, runnables, specs, todos, 🧹 QUEUE, 🖥️ DEV SERVERS, ⏳ CHECK THESE, recent logs; long specs and logs cut by `excerpt.go`, long structure doc and docs flagged) → `emitContext` (inline, or `.mem/local/onboard.md` past 14,000 bytes) → `renderOnboardInstruction`.
- **Folder onboard** (`cli/folder.go`): `autoUpdate` → `applyFolderUpdates` → `writeContext` → `renderFolderInstruction`. No folder path reaches `git`, `converge`, `hooks`, `release` or `templates`.
- **Sync and sharing** (`cli/sync.go`): `catchUp` (`converge.Sync` → templates → 📥 INCOMING) → `converge.Push` → report and instruction lines. `share` does this for `mem sync`, `task complete` and `spec complete`.
- **Work records**: command → `work` read/write → `commitTask`/`commitRecord`/`git.Commit` (named paths only) → `share`. `log new` → `checkpoint.Cover` → log template, with 🧹 QUEUE and 🖥️ DEV SERVERS; `log commit` → commit log and named records → sync and push.
- **Hooks**: `post-commit` → `checkpoint.CommitLines`. Claude Code and Codex run `hook prompt` (turn start) and `hook compact` (digest after compaction); Cursor runs `hook stop` (turn end).
- **Promotion** (`cli/promote.go`): `release.Prepare` → plan → for production with notes, a draft, then `--confirm` → `release.Execute` → 🖥️ DEV SERVERS with `promotionSteps`. `promote_pr.go` covers `[release] production_pr`; `deploy.go` releases everything at once.
- **Templates** (`cli/template*.go`): `templates.Open` → `templates.Sync` → todos for new conventions and change notes → publish.

## Common Changes

- **Add or change a command:** its file in `internal/cli` (the group's `*Command()` and a subcommand function); register a new group in `New` in `root.go`; add it to `notInFolder` when it needs Git; describe it in `internal/agentsmd/readme.md`; test it through `New()` in the file's `_test.go`. Add it to `instructions.md` only if agents need it routinely.
- **Change what onboard shows:** a section function in `onboard_context.go`, called by `writeContext`, which records what the instruction needs in `contextState`; its byte budget next to it, since every session reads the context; the instruction step in `renderOnboardInstruction` in `onboard.go`; folder projects in `folder.go`. Update the readme's Onboard section.
- **Change the managed instructions:** `internal/agentsmd/instructions.md` (and `instructions_folder.md` for folder projects), never `AGENTS.md`, which onboard regenerates. Keep them to routine conventions; details go to help, the readme and stdout.
- **Change the guide:** `internal/agentsmd/readme.md`, in the same commit as the behaviour it describes, and only for implemented behaviour.
- **Add a config key:** the matching struct in `internal/project/project.go`; a schema patch in `patches.go` only when existing configs must change; the readme's config.toml section.
- **Add a field or state to a work record:** the record's file in `internal/work`, the commands that print it in `internal/cli`, and the readme's Work records section.
- **Add a hook or nudge:** `internal/cli/hook.go` for the command, `internal/checkpoint` for what it measures, `internal/agenthooks` or `internal/hooks` for installing it.
- **Touch anything a folder project reaches:** keep it free of `git` and of commit, push, branch and release wording; `internal/cli/folder_test.go` checks both.
- **Release behaviour:** `internal/release`, with `cli/promote.go` and `cli/deploy.go` for output; update the readme's Branches and releases section.

## Entry Points

- `cmd/mem/main.go`: `cli.New().ExecuteContext(ctx)`; errors print `Error: …` to stderr and exit 1.
- Development: `go run ./cmd/mem` or `go build -o dist/mem-dev ./cmd/mem` (version `dev`).
- Release builds: GoReleaser builds `./cmd/mem` for darwin, linux and windows on amd64 and arm64, with the version and commit set in `buildinfo`.
- In this repository, the installed `mem` on PATH runs the workflow (onboard, records, hooks), and the source runs through the development commands above.

## Commands and Workflows

- Focused tests: `go test ./internal/<pkg>/ -run <Test>`.
- `mem check` runs `[checks]` from `.mem/config.toml` (`go vet ./...`, `go test ./...`), the full suite. `mem promote staging` runs it too and refuses on failure.
- CI (`ci.yml`: Ubuntu, then macOS; `windows.yml`) runs on pushes to `test` and on pull requests. It blocks nothing, and releases do not wait for it; read its result afterwards, Windows especially (CRLF, path lengths).
- Release (`release.yml`): GoReleaser on a pushed `vX.Y.Z` tag. `mem promote production --version vX.Y.Z` drafts the notes, and `--confirm` tags and pushes. Installed builds update at their next onboard, or with `mem update`.
- Branches: `dev` → `test` → `main`, with `protect = true`.

## External Interfaces

- The `git` executable and the configured remote (default `origin`).
- The target repository's files: `.mem/`, `AGENTS.md`, `.gitignore`, the agent hook files (`.claude/settings.json`, `.codex/hooks.json`, `.cursor/hooks.json`) and the Git hooks directory.
- Agent hooks run `mem hook prompt|compact|stop`; their stdout (JSON for Cursor's `stop`) joins the agent's context.
- `sh` for Git hooks, and the shell for checks and runnables (`cmd` on Windows); `lsof` and `ps` for dev servers.
- A template library: any Git URL, cloned into the user cache.
- HTTPS to the GitHub releases of `Benjamin-van-Heerden/mem` for self-update, and GitHub's REST API only for `[release] production_pr` (token from `GITHUB_TOKEN`, `GH_TOKEN` or `gh auth token`).

## Tests and Verification

- Colocated `_test.go` files per package; `internal/cli` tests drive `New()` end to end. There is no `tests/` directory yet.
- Tests build throwaway repositories in `t.TempDir()` with a bare repository as the remote, and drive the real `git`. Packages using Git start from `gittest.Main` in `main_test.go` and run in parallel unless they set environment variables or replace package variables.
- Tests never touch GitHub or need credentials; `internal/github` and `internal/selfupdate` use `httptest` servers.
- End-to-end checks of `init`, `import` or onboard run `dist/mem-dev` in a disposable repository, never in this checkout.

## Conventions and Patterns

- stdout is product behaviour: `output.Heading`, `output.Section` and `output.Instruction` give the separator style; instructions are specific to the current state and name concrete commands.
- Commands return errors to cobra; recoverable problems become ⚠️ lines or instruction text.
- Git goes through `git.Run`/`RunEnv`; small helpers stay local to the package that needs them.
- Records are Markdown with YAML frontmatter and readable slugs; task files are `NN_<slug>.md`.
- Text read from Git checkouts may have CRLF line endings on Windows; normalise to LF before writing it into a project.
- Package doc comments and short function comments explain intent; code otherwise stays uncommented.

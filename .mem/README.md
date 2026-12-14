# How mem works

<!-- Managed by mem. Replaced on onboard; change it in the mem source, not here. -->

This project uses mem, a command-line tool that builds context for coding agents and keeps the project's work records in plain files next to the code. This guide explains what mem keeps in the project and how each part behaves. The working rules for agents are in the managed block of `AGENTS.md`. Every command has `mem <command> --help`, and mem's own output says what to do next in the current state.

Some parts apply only to Git projects. A folder project (`mode = "folder"`) has no Git, and the [last section](#folder-projects) says what it leaves out.

## What mem adds to a project

```text
AGENTS.md                  agent instructions: mem's managed block, the project memories, then your own content
.mem/
  README.md                this guide, rewritten by mem at onboard
  install.md               how to install mem; AGENTS.md points here when mem is missing
  config.toml              project configuration (see below)
  structure.md             living map of the codebase, included in onboard
  docs/<name>.md           project documents, printed in full at every onboard
  runnables/<name>         scripts for the commands under [runnables]
  specs/<slug>/spec.md     planned work; its tasks are in specs/<slug>/tasks/NN_<slug>.md
  specs/archive/<slug>/    completed and abandoned specs
  todos/<slug>.md          open matters, one per file
  logs/<user>_<date>_<time>.md   work logs
  templates.lock           template items and the content they last shared with their template
  setup.md                 a template's one-time setup, deleted when every step is done
  local/                   ignored by Git; output for this checkout only
.agents/skills/<name>/     skills, linked from .claude/skills/<name>
.claude/settings.json      Claude Code hooks (mem's entries only; other settings are kept)
.codex/hooks.json          Codex hooks
.cursor/hooks.json         Cursor hook
```

Everything here except `.mem/local/` is committed and shared. Most of these appear only once something uses them: `init` writes the config, the two guides, `AGENTS.md`, the hook files and the `.gitignore` entry, along with any template items and setup, then commits them on the development branch as "Set up mem" and pushes it. A file that already had uncommitted edits stays out of that commit, for you to commit with them. The rest arrives with `mem structure`, the first spec, todo or log, a template, or a file you add yourself.

A `.gitignore` rule written for something else can also match these files: a bare `logs`, common in Node projects, also matches `.mem/logs/`, and Git then never shows the work logs as something to commit. `init` and every onboard name such a rule in a ⚠️ line until it no longer matches `.mem/` (`/logs` matches only the top-level folder), and `mem log commit` refuses a log that Git ignores.

### AGENTS.md

`AGENTS.md` holds three parts, in order:

- **The managed block** between `<mem>` and `</mem>`. Onboard rewrites it from the installed mem, so edits to it are lost. Change mem itself to change it.
- **The memories block** between `<memories>` and `</memories>`. These are lasting project conventions, one `## <name>` section each. Change them with `mem memory set <name> "<text>"` and `mem memory remove <name>`; `mem memory list` shows them. Some agents read only the first 32 KiB of `AGENTS.md` (Codex by default), so mem warns when the file is larger and asks the agent to agree with you which memories to merge, shorten, retire or turn into skills. A memory that matters only for some tasks fits a skill (below), which costs no context until it is needed.
- **Your own content** after both blocks, which mem never touches.

## config.toml

```toml
schema = 5                  # project format; onboard upgrades older projects
name = "shop"
description = "One line about the project, shown at the top of onboard"

[git]
remote = "origin"
development = "dev"         # where all work lands
staging = "test"            # preview releases; CI deploys it
production = "main"         # releases; CI deploys it
protect = true              # Git hooks keep staging and production promotion-only
# single_branch = true      # instead of staging and production: no releases (see Branches and releases)
# base = "main"             # on a long-lived branch built on released code: take that branch in by merge only

[checks]
commands = ["npm run lint", "npm test"]   # see Checks

[runnables]
routes = "bun scripts/print-routes.ts"    # see Runnables

[structure]
ignore = ["migrations/**"]  # files that do not count as work
include = ["docs/*.md"]     # files that count although the built-in rules leave them out

[templates]
source = "https://github.com/Benjamin-van-Heerden/mem-templates.git"
use = ["base", "nextjs-web"]  # later templates win when two provide the same item
exclude = ["skill:old-guide"] # items you deleted; written by mem

[release]
# notes = true              # production releases wait for release notes the user confirms
# version_tags = true       # name releases with --version vX.Y.Z instead of a date tag
# production_pr = true      # production releases go through a GitHub pull request

[claude]
# compact_hook = false      # leave out the catch-up after compaction
# prompt_hook = false       # leave out the work-log nudge with each message

[codex]
# compact_hook = false
# prompt_hook = false

[cursor]
# stop_hook = false         # leave out the work-log follow-up at the end of a turn
```

`init` writes `schema`, `name`, `description` and `[git]`, and `[templates]` or `[release]` when its flags ask for them; every other table is optional. A pattern without a slash matches file names anywhere, and one with a slash matches whole paths, with `**` for any depth. Changes to the config are ordinary commits: commit them so every checkout shares them. mem writes this file itself, for example when it upgrades the project format or syncs template items, and keeps only the settings it knows, without comments. A table or key it does not know, such as `[check]` written for `[checks]`, has no effect: onboard, `mem check` and the checks of a release flag it with ⚠️.

## Onboard

`mem onboard` starts every session. In order, it:

1. Updates mem itself when a newer release exists (not with `--offline`), then runs the new version. With `--offline` nothing is pushed either: what onboard commits waits for the next `mem sync`.
2. Leaves staging or production for the development branch, if the checkout is on one.
3. Fetches and brings the branch up to date: fast-forward, or a rebase of commits that were never pushed. When that is not safe, as with a conflict, it changes nothing and explains the problem.
4. Applies mem's updates: upgrades the project format, rewrites the managed block of `AGENTS.md`, this guide and `install.md`, keeps the hook entries and Git hooks in place, and syncs template items. It commits and pushes what it changed. When a teammate's newer mem wrote the block, an older mem leaves the block, the guides and the hook entries as they are and says to update. Files that differ only in line endings, as in a checkout with `core.autocrlf`, are not rewritten. An `AGENTS.md` missing from the working tree is restored from the last commit, with a ⚠️.
5. Prints the context: setup in progress, the structure doc, docs, runnable output, your active specs with their tasks, other open specs and todos, the 🧹 QUEUE of records that have stood still (see below), the dev servers running from the project (see Dev servers), branches that look forgotten, and recent work logs, followed by release status and an instruction for the agent. When the context is long, it goes to `.mem/local/onboard.md` and onboard tells the agent to read all of it.

The context is read in every session, so onboard keeps it short. The structure doc and the docs are printed whole, since every session needs them, and flagged with ⚠️ when they grow long (see below). Records are shown as far as a session needs them to see where things stand: a long active spec as a digest and a long log by its start, each naming what is left out after ✂️ and the command that prints all of it. A context that is still longer than some file tools read at once says to read the file in parts.

`mem sync` repeats step 3 at any time, pushes committed work and reports what teammates pushed since the last fetch.

## The structure doc

`.mem/structure.md` is a map of the codebase: overview, layout, key modules, data flow, common changes, entry points, commands, conventions. Onboard prints it in full, and flags it with ⚠️ past 24,000 bytes, asking the agent to offer to condense it. Agents keep it current as they change what it describes, rather than regenerating it.

It is a map, not a manual. Each module gets a few lines: what it is for, the files to start from and what it depends on. Flows are short arrow chains. Common changes say which files a typical change touches and what must change with them. Behaviour, edge cases and history stay in the code and docs. An update replaces what changed rather than adding to it, so the doc stays at that level as the code grows. A project upgraded to schema 5 whose doc was written to the earlier template, without a Common Changes section, gets a critical todo to reshape it from the code.

- `mem structure` creates it from a template, with a file tree for the first research pass.
- On an existing doc, `mem structure` lists the code changed since the doc was last committed, so only the affected sections are updated.
- Past 5 changed code files or 1,000 changed lines, onboard and `mem log new` flag it as out of date.

Markdown, `.mem/`, `AGENTS.md`, lockfiles, binaries and generated or vendored files do not count as code changes. A file that only moved counts as one changed line, since a move changes where things are; a new binary or data file counts none. `[structure] ignore` and `include` adjust this.

## Docs

Every `.mem/docs/<name>.md` is printed in full at every onboard, in name order, so each one costs context in every session. Use docs for what every session needs: product rules, a domain glossary, an integration's constraints. Guides that matter only for some tasks belong in skills, which agents load when they are relevant. When the docs together pass 12,000 bytes, onboard flags them with ⚠️ and their sizes, and asks the agent to offer to shorten them or move such guides into skills.

## Runnables

A runnable is a command whose output joins the onboard context under a heading with its name. Use runnables for focused context that changes with the code, such as the database models, the design tokens or the routes, instead of pasting whole files into a doc. They are listed under `[runnables]` in `.mem/config.toml`, one `name = "command"` each:

```toml
[runnables]
routes = "bun scripts/print-routes.ts"
models = "python3 .mem/runnables/models.py"
schema = "npm run --silent db:summary"
```

- At each onboard, every entry runs through the shell (`sh`, or `cmd` on Windows) from the repository root, in name order.
- The command can name any interpreter, call a script in `.mem/runnables/` or elsewhere, or reuse one of the project's own scripts. When the command names the interpreter, the script needs no executable bit or shebang.
- Each runs with a 15-second limit; one that runs longer is stopped together with the processes it started. Its stdout is included, cut off after 20,000 characters. Stderr is not shown, apart from the first line when it fails.
- A failure or timeout prints a ⚠️ line, and onboard carries on.

`.mem/runnables/` is the place for scripts written only for onboard. A file there does not run unless an entry names it. For example, `.mem/runnables/routes.sh`, listed as `routes = "sh .mem/runnables/routes.sh"`:

```sh
# The API routes, so agents know what exists without reading every handler.
grep -rhoE '(get|post|put|delete)\("[^"]+"' src/api | sort -u
```

Keep the output short: it is read at the start of every session. The interpreter a command names must be installed on every machine that runs onboard, including Windows ones if the team has them.

Runnables were files that ran by themselves until schema 3. The upgrade to schema 3 lists each executable file in `.mem/runnables/` as an entry that runs it as before, and records a critical todo to review the entries with the user.

## Work records

Records are Markdown files with YAML frontmatter, named by a readable slug made from the title. Commands accept the slug or an unambiguous title. The start of a slug is not enough: the error offers the slugs that begin with it. They are for planned or tracked work: ordinary coding needs none of them.

### Specs and tasks

A spec is a larger piece of planned work: `.mem/specs/<slug>/spec.md`, with sections for Overview, Goals, Technical Approach, Success Criteria and Notes. Its tasks are ordered steps in `.mem/specs/<slug>/tasks/NN_<slug>.md`.

- A spec moves from `draft` to `active` to `completed` or `abandoned`.
- `mem spec new "<title>"` creates a draft. `mem task new "<title>" "<description>" --spec <spec>` adds a task.
- `mem spec start <spec>` assigns the spec to you, marks it active and publishes that.
- `mem task complete <task> "<notes>" <path>...` commits the named paths together with the task record. The task title is the commit subject and the notes are the body. It then syncs and pushes. Without paths only the task record is committed, for a task whose work is already committed, and `--all` commits every change in the working tree instead. When the commit fails, for example over a mistyped path, the task stays open and the command can be run again. A task is completed only in a started spec.
- `mem task drop <task> "<reason>"` records that a task will not be done, when the user decides so: the task becomes `dropped`, with the reason in its body. Only the task record is committed, then mem syncs and pushes. A dropped task counts as settled, so the spec can still be completed, and the decision stays in the spec's own record.
- `mem spec complete <spec>` refuses a draft, and refuses while tasks are pending (neither completed nor dropped) or the branch is out of step with the shared codebase. Otherwise it moves the spec to `.mem/specs/archive/`, commits that, syncs and pushes.
- `mem spec abandon <spec> --reason "<why>"` archives a spec without completing it.

Onboard shows your active specs with their tasks. They share 12,000 bytes: a spec whose text and pending tasks fit its share is printed whole. A longer one is shown as a digest: the start of its text, its task list, and the description of its next pending task only. `mem spec show <spec>` prints all of it, and the digest says to read that before working on the spec. `mem spec new` and `mem spec start` name your other specs that are finished or stalled, so new spec work does not leave them behind.

### The queue

Specs and todos must not pile up, so onboard shows a 🧹 QUEUE of the records that have stood still, and its instruction tells the agent what to do with each:

- **Finished specs**, open specs whose tasks are all completed or dropped. The agent checks each Success Criterion against the code and completes the spec without asking first, even when you have named other work, then tells you. A finished spec assigned to someone else is only pointed out.
- **Stalled specs**, active specs whose directory has had no commit for 14 days. The agent puts each to you with its next task: do it now, record it as done, drop it, or abandon the spec.
- **Drafts not started** for 14 days. The agent asks whether to start or abandon each.
- **Todos due for review** (see Todos), five at a time, longest unreviewed first, so a backlog clears over a few checkpoints. The agent checks each against the code: it deletes those that are done and tells you, asks you about those that look obsolete, and confirms the rest with `mem todo priority`. It does this before new work unless you decide otherwise.

A folder project's queue has todos only. Branches that are not merged and have had no commit for 14 days are listed separately, under ⏳ CHECK THESE.

### Todos

A todo is a standalone matter that needs attention, including a blocker or a decision waiting on someone: `.mem/todos/<slug>.md`, with a title, a priority, a creation time and a description. It has no states: it is open until it is done or no longer relevant, and then it is deleted with `mem todo delete <todo>`, a removal you commit with the work.

Each todo has a priority, which the agent chooses unless the user names one:

- **critical**: blocks work or leaves something broken. While a critical todo is open, onboard's instruction asks the agent to raise it first and take it up before anything else, even when the user has already named other work, unless the user decides otherwise.
- **high**: should come next.
- **medium**: ordinary work, and the priority of a todo that records none.
- **low**: can wait.

`mem todo new "<title>" "<description>" --priority <priority>` sets it, and `mem todo priority <todo> <priority>` changes it.

A todo must not sit unread. `mem todo priority` also marks it reviewed (`reviewed_at`): setting a priority, even the same one, is how someone confirms after a review that the todo is still needed. A todo nobody has reviewed for 14 days, counted from its creation when it never was, is due for review. From then on it climbs one priority level for every further 14 days without a review (a medium todo shows as high at 28 days, a low one as medium at 28 and high at 42), and stops at high, because a critical todo takes over the next session. mem works the raised priority out when it shows and sorts todos, as `high (raised from medium)`, and never writes it to the file; a review puts the todo back at the priority it was given. Onboard, `mem todo list` and `mem log new` list todos most urgent first by that priority, the longest unreviewed first within a priority, with their age. Critical todos are only ever set by hand.

### Work logs

A work log records a stretch of work as fact: its goal, what was done, decisions, the files affected and notes. It is never updated afterwards, so anything still open goes into a todo instead.

- `mem log new` creates `.mem/logs/<user>_<YYYYMMDD>_<HHMMSS>.md` from a template, listing your commits and the files they touched since your last log or completed task. It also shows the open todos, the 🧹 QUEUE (see The queue) and the running dev servers (see Dev servers), and its instruction has the agent settle the queue before it writes the log: a log point is where finished specs get completed and todos reviewed, so the queue is raised again as work builds up.
- `mem log commit [<log>] <path>...` commits your newest log, or the one you name: `mem log new` prints the command with its log's name, so two sessions writing logs in one checkout each commit their own. It refuses a log with unfilled placeholders, also one named as a record. Otherwise it commits the log with the `.mem/` records you name, such as todos you added, deleted or re-confirmed, then syncs and pushes. A named path that holds nothing to commit, such as a todo whose removal is already committed, is reported and left out.
- Logs are written at checkpoints: a completed spec, a release, the work-log nudge, the user wrapping up. A log is never the end of a session. `mem log new` lists the commits and files since your last log, so the log written when a spec completes covers that spec's tasks.
- A record file that cannot be read, such as one whose frontmatter was removed by hand, is left out of the listings and named under ⚠️ UNREADABLE RECORDS at onboard and in `mem todo list` and `mem spec list`, until the file is fixed. A value that only lacks quotes, such as a title with a colon, is read as written.
- mem nudges for a log as your work since the last checkpoint grows. A log is suggested from 5 commits, 10 files or 500 lines, and due from 10 commits, 20 files or 1,200 lines. The nudge comes after commits, with your messages, after compaction and, in Cursor, at the end of a turn.

Onboard shows your latest log, and up to two more of yours from the last 14 days while they fit 8,000 bytes together, and lists other recent ones by title. A latest log longer than that is cut there; `mem log show <log>` prints all of it.

## Memories and skills

A memory is a lasting convention, kept in the memories block of `AGENTS.md`, so every agent reads it at the start of every session. It is not for progress on the current work.

A skill is a folder in `.agents/skills/<name>/` with a `SKILL.md` and anything it needs; the `SKILL.md` frontmatter gives its `name` and a `description` of when to use it. Claude Code reads skills only from `.claude/skills/`, so onboard links `.claude/skills/<name>` to every skill that lacks that link, including skills an agent writes by hand, and publishes the link once the skill is committed. A memory that matters only for some tasks fits a skill better. Agents load a skill when its description fits the task, so a skill can hold a long guide without costing context in every session.

## Templates

A template library is a Git repository with a folder per template, holding memories, skills, docs, runnables and change notes, and optionally a one-time setup. `[templates]` in the config names the library and the templates this project uses.

- `mem init --template <name>` and `mem template use <name>` draw a template's items into the project. A template runnable is a script installed in `.mem/runnables/` with the executable bit, and installing it adds an entry that runs it directly (`name = ".mem/runnables/<name>"`), unless the project already has an entry by that name. A template runnable therefore needs a shebang.
- Each onboard and `mem sync` compares every item with its template. `.mem/templates.lock` records the content each item last shared with its template. mem adds missing items and updates the ones the project has not edited. It reports items edited locally or on both sides, and turns an item you delete into an `exclude` entry; for a runnable that also removes the entry that ran it. An update to a runnable never adds its `[runnables]` entry back, so one you turned off by removing the entry stays off. Files in a skill's folder that the project's `.gitignore` ignores, such as `__pycache__` or `.env`, are no part of the skill: they are not local edits and are not promoted.
- mem keeps its own clone of the library on each machine and brings it to exactly what the library's remote holds, also after a force-push there. When the library cannot be reached, or with `--offline`, mem installs what is missing from the clone and takes no update from it, since a teammate's sync may already have brought a newer version. A mistake in the library, such as a renamed template, is a ⚠️ at onboard and never stops it.
- A new or changed template memory becomes a todo to check the existing code against it, since a memory only guides new work. A template's change note that the project has not seen also becomes a todo.
- `mem template promote <memory|skill|doc|runnable> <name>` sends a project's item to its template, so other projects receive it at their next onboard. It refuses a template that a later one in `use` overrides for that item, since the next sync would undo it. `mem template reset` takes the template's copy back, and `mem template list` shows where each item stands.
- `.mem/setup.md` holds the setup steps of the templates `init` used, with a checkbox heading per step. Onboard leads with it until every step is ticked and the file is deleted.

## Checks

`[checks] commands` lists the project's checks, such as its linter, type checker and tests. They run from the repository root, in order, and stop at the first failure.

- `mem promote staging` and `mem deploy` run the checks and refuse when they fail, so what reaches staging passed on the machine that promoted it. The checks run on the files of the checkout, so both also refuse unless it holds exactly the commit being promoted with nothing uncommitted, untracked files included: run `mem sync` on the development branch first, and for `--to <commit>` check that commit out (`git switch --detach <commit>`). No release waits for CI, and agents need not run the checks before each commit.
- A single-branch project has no promotion, so `mem task complete` and `mem spec complete` run the checks there instead, and a failure leaves the task or spec open.
- `mem check` runs them on request.

## Branches and releases

Work lands on the development branch. Releases only fast-forward the staging and production branches along the development history, and CI deploys them, so there is one history and nothing reaches production without having been on staging.

- `mem promote staging` moves staging to the development branch, or with `--to <commit>` to an earlier development commit. It runs the checks first.
- `mem promote production` moves production to staging and tags the release with a summary of what shipped. `[release] notes`, `version_tags` and `production_pr` change how the release is named and recorded. It refuses when staging holds commits that development lacks, or production commits that staging lacks, such as a hotfix made there: the error gives the steps that bring them into development first. With `notes`, the draft's first line records the commit the notes were written for, and `--confirm` refuses a draft without it or one written for another commit. With `version_tags`, the version must come after every released version.
- `mem deploy` does all of this in one step without notes or review. It is meant for the user to run.
- Onboard reports the latest release, how far staging and development are ahead, and any commits on staging or production that development lacks.
- To back out a release, revert its commits on the development branch (`git revert`) and release again: staging and production only ever move forward, and mem never resets them.
- When the Git host protects the production branch and takes only pull requests, a release's push is rejected: set `[release] production_pr = true`, and releases go through a pull request that mem opens and completes.
- After a release that mem pushes itself, `mem promote` and `mem deploy` list the project's dev servers (see Dev servers). A release needs none, so the agent stops the ones its own session started without asking. Every other one goes to you, also a detached one nothing is connected to: it may be a tunnel or a local database set up on purpose.

Other branches are based on the development branch. mem keeps a short-lived branch rebased onto it when that is clean, and nudges to merge it back as a fast-forward, pushing through `mem sync` and deleting the branch afterwards. When that rebase conflicts on a branch you have pushed, mem asks for it to be done by hand and publishes the result at the next `mem sync`. A branch that has been merged, or whose changes are already in the development branch as after a squash merge, is left as it is: mem says so and suggests deleting it. A branch cut from staging or production instead, such as a hotfix, is left alone too: mem never rebases it onto unreleased work. mem pushes a branch only to the branch of the same name on the remote, whatever it was created from. When a branch other than your own feature branch was force-pushed by someone, mem neither follows the rewrite nor pushes the dropped commits back: it lists them and leaves the choice to you. A long-lived branch built on released code sets `[git] base` and takes that code in by merge commits only.

A single-branch project (`[git] single_branch = true`) has only its development branch and makes no releases: `mem promote` and `mem deploy` refuse.

## Dev servers

Agents start dev servers and forget them, and with several sessions at once they add up. On macOS and Linux, onboard and `mem log new` list under 🖥️ DEV SERVERS the processes that listen on a port and work inside the project or one of its worktrees, never anything else on the machine. For each they show the port, how long it has run, its CPU, whether anything is connected to it (a browser, a proxy or another server using it), who started it (this agent session, another one still running, a detached process whose starter has exited, or something outside an agent session).

The agent stops a server with `mem servers stop <pid>`, never any other way. It stops the process that started the server, such as `bun run dev`, and everything under it, so no child is left running on its own, but never a shell, a terminal multiplexer, an agent or anything the session itself runs under: SIGTERM first, then SIGKILL for whatever still runs 5 seconds later. It reports what stopped. It looks the servers up again first and refuses, stopping nothing, when a pid is not one of the project's dev servers at that moment, so a reused pid, a shell, an agent or anything else on the machine is never signalled.

The agent keeps the servers its current work still needs without mentioning them, and asks you before stopping any other. A detached server is not necessarily abandoned: a local proxy runs that way on purpose, and its connections show that it is in use. Servers of other agent sessions that are still running are left to those sessions, and named only once they have run for a day or use over 25% CPU. Shells and agents are never stopped. After a release the rule is looser (see Branches and releases). Folder projects have no dev servers.

## Hooks

**Agent hooks** put mem's state in front of the agent at the right moments. `init` and onboard keep mem's entries in each file and leave the rest alone. mem's entry is always written as mem defines it; hooks of your own run beside it, and one you put in the same group as mem's command is moved to a group of its own with the same matcher:

- In **Claude Code** (`.claude/settings.json`), `mem hook compact` runs after compaction. It catches up with the remote like `mem sync` and prints a short digest of the active work, naming your finished specs that are still open. `mem hook prompt` runs with each user message and prints the work-log nudge when one is called for. It also reminds the agent to complete your finished specs: once for each set of them, and again after a day while they stay open (`.mem/local/queue_nudge` remembers what it last said).
- **Codex** (`.codex/hooks.json`) runs the same two hooks, but only in a trusted project, and only after each user has approved them in `/hooks`, in every checkout or copy of the project.
- In **Cursor** (`.cursor/hooks.json`), `mem hook stop` runs at the end of a turn and asks for a work log when one is due.

The `[claude]`, `[codex]` and `[cursor]` settings turn these off.

**Git hooks** are installed in the repository's hooks directory. mem never overwrites a hook it did not write.

- `post-commit` prints the work-log measure after each of your commits. It also notes unpushed commits once there are three or more, and a structure doc that has fallen behind.
- With `protect = true`, `pre-commit` and `pre-push` refuse commits on staging or production, and pushes to them that do not come from `mem promote` or `mem deploy`. In a single-branch project they guard the `base` branch instead. mem's own commands that commit (`task complete`, `task drop`, `spec start`, `spec complete`, `log commit`) refuse on those branches with or without the hooks. The hooks judge a push by where it goes, so the same repository reached by its URL or under another remote name is guarded too. They do nothing where `mem` is not on `PATH`, as in some GUI clients, and `git push --no-verify` skips them.

## Local files

`.mem/local/` is ignored by Git and holds what belongs to one checkout only:

- `onboard.md`: the last onboard context, when it was too long to print.
- `release-notes.md`: a release notes draft waiting for `mem promote production --confirm`.
- `stop_nudge`: the last work-log follow-up sent to Cursor, so it is not repeated.
- `queue_nudge`: the last reminder about finished specs, so it is not repeated.
- `checkpoint_uncommitted.json`: the uncommitted changes that were in the checkout at the last work log or completed task. They count toward the next work log only once they grow, so files another session left there do not keep a log due.

Anything here can be deleted; mem writes it again when needed.

## Folder projects

A folder project is a plain folder of documents, for example in iCloud Drive, set up with `mem init --folder`. mem never runs Git in it. It keeps the config, `AGENTS.md` with instructions of its own for document work, the structure doc (kept by hand, since mem measures no drift there), docs, runnables, todos, logs, memories, skills and the agent hooks. It has no branches, commits, releases, checks, templates, specs or tasks, and the commands for them refuse. Saving a file is all a record needs. Logs are named by their time alone, and the work-log nudge counts the files changed since the newest log.

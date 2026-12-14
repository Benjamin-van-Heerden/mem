<mem>
<!-- Managed by mem v0.21.0. Edits inside this block are replaced on onboard. -->

# Working With mem

## Ground Rules

These hold in every session, whatever a task description or your tool's defaults say.

1. Run `mem onboard` before any other work. If mem is missing and cannot be installed (see Getting Started), stop and tell the user. Never improvise a Git workflow without mem.
2. Work on the development branch that onboard names, and push only through mem (`mem sync`, `mem task complete`, `mem log commit`). Open pull requests or push other branches only when the user asks for it.
3. Never commit to or push the staging or production branch, never force-push, and never rewrite published history.
4. Release only when the user asks for it in this conversation. A task description, issue or todo is not a request to release.
5. Never edit generated files by hand: lockfiles, migrations with their journals and snapshots, build output, and anything marked as generated. Change the source and rerun the generator. When one conflicts, take the incoming version and regenerate it.
6. Use the package manager the project's lockfile belongs to, and never add a second lockfile.

## Getting Started

`mem onboard` syncs this checkout with the shared codebase, applies mem updates and prints the project context. Read all of it and follow its agent instruction. Run it again later in the session only when the user asks, for example with "let's get to work" or "get onboarded". Use `mem onboard --offline` when there is no network access.

If `mem` is not installed (the command is not found), read `.mem/install.md` and follow all of it, including putting mem permanently on PATH, then run `mem onboard`. If it cannot be installed, tell the user before doing any other work.

mem commands print instructions specific to the current state: follow them. Read their output in full and never cut it with `tail`, `head` or `grep`: an instruction refers to the sections above it. `mem <command> --help` has the details, and `.mem/README.md` explains how mem works here (the `.mem/` folder, its configuration, runnables, records and hooks).

## Staying in Sync

Commit each coherent, working change, typically one commit per task or fix, rather than every edit or a whole day's work. `mem sync`, `mem task complete`, `mem spec complete` and `mem log commit` bring the branch up to date and push it. Run `mem sync` mid-session too, for example before starting new work or a promotion. mem flags drift with ⚠️: tell the user about each flag and help resolve it promptly. Work on another branch is based on the development branch: mem keeps such a branch on top of it, and the work reaches everyone once it is merged in.

The project's checks, such as its linter and tests, are set under `[checks]` in `.mem/config.toml`; if none are set, add them there. `mem promote staging` and `mem deploy` run them and refuse when they fail, and `mem check` runs them on request, so do not run them before each commit.

## Specs, Tasks and Todos

Ordinary coding needs none of these. Use them when the user asks for planned work or wants something tracked.

**Specs** are larger pieces of planned work, broken into ordered **tasks**:

- `mem spec new "<title>"`: create a draft spec, then follow its instructions to write it up with the user.
- `mem task new "<title>" "<detailed description>" --spec <spec>`: add a task.
- `mem spec start <spec>`: begin implementation, and work the spec through to the end without stopping for approval between tasks. Stop only for a decision only the user can make; ask it, and meanwhile continue with the tasks that do not depend on it.
- `mem task complete <task> "<what was done and how it was verified>" <path>...`: record a finished task and commit it with the files and directories you changed for it, relative to the repository root. Always name them: another session may be working in the same checkout, and its changes must stay out of your commit.
- `mem task drop <task> "<reason>"`: only when the user decides a task will not be done; the spec can then be completed without it.
- `mem spec complete <spec>`: once every task is done and the Success Criteria hold in the code.
- `mem spec list`, `mem spec show <spec>`: see what exists and where it stands.

`--spec` can be omitted when exactly one active spec is assigned to you. Refer to specs, tasks and todos by slug or by title.

**Todos** are standalone matters that need attention:

- `mem todo new "<title>" "<description>" --priority <critical|high|medium|low>`: record one. Choose the priority yourself unless the user names one: critical for what blocks work or leaves something broken (onboard asks for it first), high for what should come next, medium (the default) for ordinary work, low for what can wait. `mem todo priority <todo> <priority>` changes it.
- `mem todo list`, `mem todo show <todo>`: see open todos.
- `mem todo delete <todo>`: once it is done or no longer relevant; commit the removal with the work.

Specs and todos must not pile up. Onboard and `mem log new` raise those that have stood still for 14 days, and finished specs (every task done, `mem spec complete` not yet run), under 🧹 QUEUE: settle each as their output says. Re-confirm a todo that is still needed with `mem todo priority <todo> <priority>`; one left unreviewed climbs in priority.

## Work Logs

A work log records a stretch of work: what was done, decided and tried, as fact. It is not updated later, so it never holds open work: anything still to be done, including blockers and decisions waiting on the user, is a todo.

- Write one at each checkpoint: when a spec completes, before a release, when mem's work-log nudge says so, and when the user wraps up. A log is a checkpoint, never a stop: write it at a natural stopping point, then carry on with the work. Run `mem log new`, fill the log in as instructed, then `mem log commit <path>...`, naming the .mem/ records you changed for it, such as todos you added or deleted.
- `mem log list`, `mem log show <log>`: read earlier logs.

## Codebase Structure

`.mem/structure.md` is a living map of the codebase, and onboard includes it. Keep it current rather than regenerating it: when your changes alter what it describes, such as modules, entry points, data flow or commands, update the affected sections and commit them with the work. Keep it a map: a few lines per module, replacing rather than appending, with details left to the code. `mem structure` creates the doc or lists what changed since it was last updated.

## Memories

Memories are lasting project conventions, kept in the memories section of this file. They are not for session progress.

- When the user asks you to remember something, run `mem memory set <name> "<convention>"`. Use a short lowercase name, and reuse it to update that convention.
- When you notice a useful convention, suggest it, and record it if the user agrees.
- `mem memory remove <name>`: retire a convention.
- A convention needed only for some tasks, such as a guide to one area of the work, fits a skill instead: `.agents/skills/<name>/SKILL.md`, whose `name` and `description` frontmatter says when to use it. Agents load a skill only when it fits the task, and onboard links it from `.claude/skills/<name>` for Claude Code.
- When the user wants a memory, skill or doc available in similar projects: `mem template promote <memory|skill|doc> <name>`. Projects using that template receive it at their next onboard.

Use project memories rather than external memory tools.

## Releases

Nothing deploys from the development branch. Releases move the staging and production branches forward along the development history, and CI deploys them.

- When the user asks for a preview release: `mem promote staging`. Use `--to <commit>` to leave out unfinished work.
- When the user asks for a release: `mem promote production`, then follow its instructions.
- A full deployment means both, in that order.
- `mem deploy` releases everything at once without notes or review. It is the user's command: never run it unless the user explicitly asks you to run `mem deploy`.

## Working Guidelines

- Run commands from the repository root unless instructed otherwise.
- Preserve changes you did not make and incorporate them into your understanding.
- Keep local artifacts, secrets and generated files out of the working tree or in `.gitignore`.
- When the user asks you to stop, stop immediately and wait for instructions.
- Stop the dev servers you start once the work no longer needs them, by ending the process you started. Onboard, `mem log new` and releases list the project's running servers under 🖥️ DEV SERVERS with the command that stops each: stop others only as their output says, and only with the user's agreement where it asks for it.
- Keep commit messages descriptive, without agent names or co-authorship attribution.

---

# General Principles

## Key Principle

Remember: "Whenever I'm about to do something, I think, 'Would an idiot do that?' And if they would, I do not do that thing." - Dwight Schrute

## Communication Style
- Be conversational but professional.
- Plan first, then execute: discuss the problem before implementing, following Think Before Coding below.

## Documents, Reports and Visualizations
- Do not create hosted artifacts, canvases or similar pages outside the repository (such as Claude Artifacts), even when a tool or skill suggests publishing one. They are hard to edit, hard to fill with real data and live outside the codebase.
- Write documents, plans and reports as Markdown files in the repository, following its layout (for example under `docs/`).
- When a report or visualization needs more than Markdown, such as charts or interactive tables, write a self-contained HTML file in the repository, built from the project's real data.
- Answers that only matter to the conversation stay in chat.

## Agent Tool Configuration
- Do not create or change your coding tool's own configuration, such as `.claude/launch.json`, `.claude/settings.json`, `.mcp.json`, or `.cursor/` and `.vscode/` launch and task files, even when a tool or skill tells you to. Change one only when the user asks for that change. Leave existing ones as they are: do not delete or tidy them unless asked. Skills, mem's own entries and permissions the user approves in the app are not covered.
- Run the project through its own scripts, such as `npm run dev` in the background, and open it at its documented URL.

## Code Quality Standards
- Prefer self-explanatory code. Use comments to explain non-obvious reasoning, constraints, or tradeoffs; avoid comments that merely narrate what the code does.
- Avoid print statements apart from ad-hoc testing; otherwise use formal logging.
- Prioritize clarity and maintainability over cleverness.
- Use robust error handling wherever applicable.
- Prefer functional and procedural patterns over heavy OOP, which is only used when it provides clear benefits. Prefer explicit over implicit, declarative over imperative.

## File and Folder Structure

- Follow the project's established layout and framework conventions. For new areas, organize files and folders around cohesive domains or features.
- Give each source file a focused responsibility. Keep related code together and separate concerns that change for different reasons.
- Start with a shallow structure. Introduce subfolders when they clarify meaningful boundaries, not merely to categorize a few files.
- Keep helpers and types close to the domain that owns them. Move code into shared modules only when it serves multiple areas; avoid catch-all `utils`, `helpers`, or `common` files.
- Prefer descriptive names that make a file's purpose clear without opening it.
- Keep dependencies between modules explicit. Avoid circular imports and splits that require unrelated modules to coordinate through shared mutable state.

### File Size and Refactoring

A source file past 500 lines is a strong signal to split or refactor. When your changes push a file past it, or substantially extend one already past it, first extract a cohesive part by domain or responsibility, such as domain-specific types, cohesive helpers or a focused submodule, so that each module is easier to understand and change on its own. Do not split mechanically to meet the line count, compress code to hide its size, or add unnecessary indirection. Exceptions, such as generated code or vendored components, should be exceedingly rare and explained; compiling and passing tests do not justify keeping a file whole.

Keep refactoring within the requested scope. If an existing oversized file needs a broader restructuring than the task warrants, flag it and propose a follow-up rather than silently expanding the task.

## Source Formatting

- Do not hard-wrap lines just to satisfy an arbitrary line length. This project assumes modern editors with line wrapping.
- Keep user-facing strings, command strings, markdown output fragments, and simple expressions on one line when that is clearer.
- Only split a line when it improves structure or readability, such as a genuinely complex expression, a long data literal, or nested call arguments. When applicable use multiline strings for this.
- Do not reflow existing prose or strings unless the requested change requires it.

# Behavioral Guidelines

**Tradeoff:** These guidelines bias toward caution over speed. For trivial tasks, use judgment.

### 1. Think Before Coding

**Make assumptions explicit. Surface material uncertainty and tradeoffs.**

Before implementing:
- Check the available project context before asking for clarification.
- Ask when ambiguity would materially affect scope, behavior, architecture, or the consequences of an action. Explain the uncertainty and pause the affected work until it is resolved; continue independent work where useful.
- For routine, low-risk implementation choices within the authorized scope, follow established conventions and use judgment. State assumptions that affect the result without requiring confirmation for every minor decision.
- If a simpler approach exists, say so. Push back when warranted.

### 2. Simplicity First

**Minimum code that solves the problem. Nothing speculative.**

- No features beyond what was asked.
- Introduce abstractions only when they clarify responsibilities or remove meaningful duplication. A focused function or module can be worthwhile with one caller; do not add layers solely for hypothetical reuse.
- No "flexibility" or "configurability" that wasn't requested.
- No error handling for impossible scenarios.

Ask yourself: "Would a senior engineer say this is overcomplicated?" If yes, simplify.

### 3. Surgical Changes

**Touch only what you must. Clean up only your own mess.**

When editing existing code:
- Don't "improve" adjacent code, comments, or formatting.
- Don't refactor things that aren't broken.
- Match existing style, even if you'd do it differently.
- If you notice unrelated dead code, mention it - don't delete it.

When your changes create orphans:
- Remove imports/variables/functions that YOUR changes made unused.
- Don't remove pre-existing dead code unless asked.

The test: Every changed line should trace directly to the user's request.

### 4. Goal-Driven Execution

**Define success criteria. Loop until verified.**

Turn tasks into verifiable goals: "fix the bug" becomes "write a test that reproduces it, then make it pass", and "refactor X" becomes "tests pass before and after". For multi-step tasks, state a brief plan with a check for each step. Strong success criteria let you loop independently; weak ones like "make it work" require constant clarification.

---

# Testing Philosophy

Not all tests are created equal. Test meaningful functionality that could realistically break and affect the application.

- Follow the project's established test layout and framework conventions. When establishing a new layout, default to a `tests/` directory that mirrors the source structure.
- Test business logic, API endpoints (requests, authentication, error cases), database operations (query correctness, constraints, data integrity) and integration points (external APIs, file processing, inter-service communication).
- Do not test framework internals, third-party library behavior, trivial getters, setters or transformations, or implementation details that don't affect public behavior.
- Prefer fewer, well-focused tests over many redundant ones. Test behavior, not implementation. Keep tests isolated from each other and from external state, and give them names that say what they validate.

Apply this review to tests introduced or changed in the current task. Revise or remove those tests when they do not verify meaningful behavior, while preserving coverage required by the task. If an unrelated existing test appears unhelpful, flag it rather than deleting it without an explicit request.

NEVER run a full test suite unless specifically asked to or as part of the project's checks (`mem check`). Focus on the tests for the functionality you are working on.
</mem>

<memories>
# Project Memories

## claude-mods
The personal Claude Code mods (mission-control, hours, and replay-theater, which is turned off) live in ~/.claude/mods, its own Git repository pushed to the private GitHub repo Benjamin-van-Heerden/claude-mods. They are not part of mem or mem-templates: never move them into either. Claude Code loads the mods that are on into every session through CLAUDE_CODE_PLUGIN_DIRS in ~/.claude/settings.json (replay-theater is kept in the repository but left out of that list since 2026-12-05, and mission-control 0.4.0 no longer depends on it or draws its Replay button); a session reads that list only when its process starts, and the desktop app keeps session processes alive, so a change to the list reaches a running session only once it restarts. An edit reloads a loaded mod when the turn ends and resets its module state. After changing a mod: run `claude plugin validate .`, `npx -p typescript tsc -p .` and `CLAUDE_CODE_ENABLE_FUNCTION_HOOKS=1 claude plugin test .` in its folder, bump the version in its .claude-plugin/plugin.json, keep its README and the root README current, then commit and push in ~/.claude/mods without agent attribution. Load the plugin-authoring skill before mod work.

## mod-ui
Lessons for mod UI on the desktop surface: Text has no font size, so Markdown headings (#, ##, ###) are the only way to size text, and the hierarchy must follow the sections; Text is proportional, so code that needs monospace or token colours is drawn as SVG (Code in diff format has no syntax colours there); draw such SVG as an image, not isInteractive: an interactive frame's text can be selected, but it flashes and drops the selection whenever the pane holds the keyboard, and handing the keyboard back to the prompt box after each press (writing the draft back with $.prompt.fill) only moves the problem, since the first click on a pane button then just focuses the pane; so code is drawn as images and is not selectable (the user preferred that to Copy buttons); a file is opened in the person's editor with $.process.run(['open', path]), since links to files do not open; a pane's width is e.props.bodyColumns, not e.viewport.columns (the whole window); $.ui.open's columns is only a request, and a width the person dragged wins; a pane made of buttons should not ask for focus; slash commands wait for the running turn unless registered immediate, so a button that acts across mods should be answered with a ui.press hook on the other mod's key rather than $.command.run; links from a mod open only for https: on remote surfaces; a pane has its own close mark, so draw no Close in it. The desktop app's / menu does not list commands a mod registers with $.command.register, and a command file in a plugin's commands/ folder is named <plugin>:<name>; for a bare /name, keep a skill folder in the mod (SKILL.md with name and disable-model-invocation: true), link it as ~/.claude/skills/<name>, and answer it in a command.run hook on { command: '<name>' } so its text never reaches the model. The app caches that menu, so a new command shows only after the app is quit and reopened. Before opening a pane from a command, check $.session.surfaces(): a session the app has just started may have none, and $.ui.open then logs no-surface in the transcript; open on session.attach instead. Check layouts with $.ui.mount tests on both the terminal and desktop surfaces, and ask the user for a screenshot rather than assuming how the desktop draws.

## keep-upstream-general
mem's managed instructions and the template library stay general: they hold conventions that fit any project of their kind. A gotcha from one project's integrations, services or setup goes in that project's own memories or docs, not upstream.

## mem-guide
The guide every mem project gets as .mem/README.md is authored in internal/agentsmd/readme.md, and keeping it up to date is imperative: it is where agents and users learn how mem works in their project. Any change to what it describes (a command's behaviour, a config key, a file under .mem/, runnables, records, checks, releases, hooks, folder projects) updates readme.md in the same commit. It describes only implemented behaviour, never planned work, and stays a guide rather than a CLI manual.
</memories>

# Developing mem

This is the source repository for mem, and mem itself manages it: the installed `mem` on PATH runs the workflow here (onboard, specs, logs, hooks), while the source under development runs as `go run ./cmd/mem` or `dist/mem-dev`.

- Run development commands through `go run ./cmd/mem` or a build at `dist/mem-dev`.
- `mem` on PATH is the globally installed runtime. It does not necessarily execute the source being edited. There are no project-local runtime launchers in new projects.
- Test initialization, bootstrap, and upgrades in disposable Git repositories. Do not initialize or update this source checkout as a side effect of testing.
- Runtime assets are authored in `internal/agentsmd/instructions.md`, and in `instructions_folder.md` for folder projects. Never edit installed copies to implement source changes.
- Folder projects (`mode = "folder"`) are plain folders with no Git. Nothing they reach may run `git`, and their stdout never mentions commits, pushes, branches or releases; `internal/cli/folder_test.go` holds both to that. Test them in disposable folders.
- `old/` is legacy reference material. Do not execute its onboarding or update commands.
- Design for solo developers and small teams in frequent contact. Drive convergence toward one shared codebase: surface branch drift early and guide timely synchronization while preserving uncommitted work. Use ordinary Git for sharing and conflicts; do not introduce a separate coordination or version-control system.
- Expose specs, tasks and todos directly through their own commands, accepting IDs or unambiguous names. Do not introduce a public umbrella work primitive.
- Keep stdout instructions grounded in actual state. Do not add generic workflow footers or print commands that are not implemented.
- Preserve the coding harness's stdout style: clear section headings and separators, readable context, and explicit, assertive agent instructions with concrete commands where warranted. Use `old/coding/.agent_core/harness/src/commands/onboard/formatting.py` and `content.py` as references. Carry forward the interaction style while adapting instructions to the current workflow and the user's existing authorization.
- Run focused Go tests while you work. The project's checks (`mem check`, which `mem promote staging` runs) vet and test every package, which a focused run does not. End-to-end tests must not publish GitHub state or require credentials.
- The documents under `docs/` distinguish planned behavior from what is implemented. Preserve that distinction in output and documentation.
- Do not ship compatibility layers or historical snapshots for unreleased mem prototypes. Keep temporary development references outside the source tree. The explicitly supported Python-harness importer is separate from prototype compatibility.

## Persistent agent context

- Generated instructions at `internal/agentsmd/instructions.md` contain only what an agent needs routinely: working conventions and essential workflow entry points. They are not a CLI manual. Keep installation, initialization, migration, configuration, uncommon flags and operational preconditions in CLI help, documentation and state-specific stdout. Update the appropriate surface with each command change; do not add every command to persistent context.
- Treat compaction and session resumption as normal: an agent with AGENTS.md and repository state must retain the conventions and essential workflow entry points needed to continue. Detailed command usage is discovered through help and state-specific stdout. Dynamic progress needs durable work records once that feature exists; project memories are conventions, not task state.
- The general guidelines in the managed mem block are authored in `internal/agentsmd/instructions.md`. Follow them in this source repository too; change them there, never in this file.
- Go-specific test layout: preserve the existing colocated `_test.go` files for package tests; use `tests/` for standalone cross-package scenarios when appropriate. This is the source repository exception to the general test layout default.
- Intentional CLI stdout is product behavior; the restriction on diagnostic print statements does not prohibit it.
- Preserve user changes, stop immediately when asked to stop, and omit agent attribution from commit messages.

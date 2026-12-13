<mem>

# Working With mem

## Ground Rules

These hold in every session, whatever a task description or your tool's defaults say.

{{rule}}. Run `mem onboard` before any other work. If mem is missing and cannot be installed (see Getting Started), stop and tell the user. Never improvise a Git workflow without mem.
{{rule}}. Work on the development branch that onboard names, and push only through mem (`mem sync`, `mem task complete`, `mem log commit`). Open pull requests or push other branches only when the user asks for it.
{{- if .Single}}
{{rule}}. Never commit to or push the base branch (when the project has one), never force-push, and never rewrite published history.
{{- else}}
{{rule}}. Never commit to or push the staging or production branch, never force-push, and never rewrite published history.
{{rule}}. Release only when the user asks for it in this conversation. A task description, issue or todo is not a request to release.
{{- end}}
{{rule}}. Never edit generated files by hand: lockfiles, migrations with their journals and snapshots, build output, and anything marked as generated. Change the source and rerun the generator. When one conflicts, take the incoming version and regenerate it.
{{rule}}. Use the package manager the project's lockfile belongs to, and never add a second lockfile.

## Getting Started

`mem onboard` syncs this checkout with the shared codebase, applies mem updates and prints the project context. Read all of it and follow its agent instruction. Run it again later in the session only when the user asks, for example with "let's get to work" or "get onboarded". Use `mem onboard --offline` when there is no network access.

If `mem` is not installed (the command is not found), read `.mem/install.md` and follow all of it, including putting mem permanently on PATH, then run `mem onboard`. If it cannot be installed, tell the user before doing any other work.

mem commands print instructions specific to the current state: follow them. Read their output in full and never cut it with `tail`, `head` or `grep`: an instruction refers to the sections above it. `mem <command> --help` has the details, and `.mem/README.md` explains how mem works here (the `.mem/` folder, its configuration, runnables, records and hooks).

## Staying in Sync

Commit each coherent, working change, typically one commit per task or fix, rather than every edit or a whole day's work. `mem sync`, `mem task complete`, `mem spec complete` and `mem log commit` bring the branch up to date and push it. Run `mem sync` mid-session too, for example before starting new work{{if not .Single}} or a promotion{{end}}. mem flags drift with ⚠️: tell the user about each flag and help resolve it promptly. Work on another branch is based on the development branch: mem keeps such a branch on top of it, and the work reaches everyone once it is merged in.

The project's checks, such as its linter and tests, are set under `[checks]` in `.mem/config.toml`; if none are set, add them there. {{if .Single}}`mem task complete` and `mem spec complete`{{else}}`mem promote staging` and `mem deploy`{{end}} run them and refuse when they fail, and `mem check` runs them on request, so do not run them before each commit.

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

- Write one at each checkpoint: when a spec completes,{{if not .Single}} before a release,{{end}} when mem's work-log nudge says so, and when the user wraps up. A log is a checkpoint, never a stop: write it at a natural stopping point, then carry on with the work. Run `mem log new`, fill the log in as instructed, then `mem log commit <path>...`, naming the .mem/ records you changed for it, such as todos you added or deleted.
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
{{if .Single}}
This project has a single branch: mem makes no releases here, and nothing is promoted or tagged. Work reaches everyone when mem pushes the development branch.
{{- else}}
Nothing deploys from the development branch. Releases move the staging and production branches forward along the development history, and CI deploys them.

- When the user asks for a preview release: `mem promote staging`. Use `--to <commit>` to leave out unfinished work.
- When the user asks for a release: `mem promote production`, then follow its instructions.
- A full deployment means both, in that order.
- `mem deploy` releases everything at once without notes or review. It is the user's command: never run it unless the user explicitly asks you to run `mem deploy`.
{{- end}}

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

package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Benjamin-van-Heerden/mem/internal/agenthooks"
	"github.com/Benjamin-van-Heerden/mem/internal/agentsmd"
	"github.com/Benjamin-van-Heerden/mem/internal/buildinfo"
	"github.com/Benjamin-van-Heerden/mem/internal/checkpoint"
	"github.com/Benjamin-van-Heerden/mem/internal/converge"
	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/hooks"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/templates"
)

// applyUpdates brings the project and its managed instructions up to date with this executable.
// The schema upgrade can change the config, so it updates the caller's project.
func applyUpdates(ctx context.Context, upgrading *project.Project, online bool) ([]string, error) {
	var lines, publishPaths []string
	// Read before the upgrade, which may write the config without them.
	if warning := unknownSettings(*upgrading); warning != "" {
		lines = append(lines, warning)
	}
	applied, changed, err := project.Upgrade(upgrading)
	if err != nil {
		return nil, err
	}
	p := *upgrading
	if len(applied) > 0 {
		lines = append(lines, fmt.Sprintf("Upgraded the project format to schema %d.", project.Schema))
		publishPaths = append(append(publishPaths, p.Rel(project.ConfigPath(p.Root))), changed...)
	}

	text, err := readAgents(p)
	if errors.Is(err, fs.ErrNotExist) {
		var line string
		if text, line, err = restoreAgents(ctx, p); err == nil {
			lines = append(lines, line)
		}
	}
	if err != nil {
		return nil, err
	}
	// A checkout with CRLF line endings (core.autocrlf) is compared as Git stores it; otherwise every clone's first
	// onboard would rewrite the file and find nothing to commit.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	refreshed, newer, err := agentsmd.Refresh(text, buildinfo.Version, instructionKind(p.Config))
	if err != nil {
		return nil, err
	}
	switch {
	case newer != "":
		lines = append(lines, fmt.Sprintf("AGENTS.md was written by mem %s, which is newer than this mem (%s). Tell the user to update mem.", newer, buildinfo.Version))
	case refreshed != text:
		status, _ := git.Run(ctx, p.Root, "status", "--porcelain", "--", "AGENTS.md")
		if err := writeAgents(p, refreshed); err != nil {
			return nil, err
		}
		if status != "" {
			lines = append(lines, "Refreshed the mem instructions in AGENTS.md. It already had uncommitted edits, so commit it together with them.")
		} else {
			lines = append(lines, "Refreshed the mem instructions in AGENTS.md.")
			publishPaths = append(publishPaths, "AGENTS.md")
		}
	}
	for _, g := range agentsmd.Guides {
		if newer != "" {
			// The teammate's newer mem wrote the guides and hook entries too; putting this version's back would
			// have the two machines undo each other at every onboard.
			break
		}
		status, _ := git.Run(ctx, p.Root, "status", "--porcelain", "--", g.Path)
		switch changed, err := g.Write(p.Root); {
		case err != nil:
			return nil, err
		case changed && status != "":
			lines = append(lines, "Updated "+g.Path+". It already had uncommitted edits, so commit it together with them.")
		case changed:
			lines = append(lines, "Updated "+g.Path+", "+g.About+".")
			publishPaths = append(publishPaths, g.Path)
		}
	}
	ignoreStatus, _ := git.Run(ctx, p.Root, "status", "--porcelain", "--", ".gitignore")
	added, err := ensureIgnored(p.Root, localIgnore)
	if err != nil {
		return nil, err
	}
	if added {
		if ignoreStatus != "" {
			lines = append(lines, "Added .mem/local/ to .gitignore. It already had uncommitted edits, so commit it together with them.")
		} else {
			lines = append(lines, "Added .mem/local/ to .gitignore.")
			publishPaths = append(publishPaths, ".gitignore")
		}
	}
	if tracked, _ := git.Run(ctx, p.Root, "ls-files", "--", ".mem/local"); tracked != "" {
		lines = append(lines, "⚠️ Files under .mem/local/ are committed, but they are local to each checkout. Stop tracking them with `git rm -r --cached .mem/local` and commit that.")
	}
	lines = append(lines, ignoredRecords(ctx, p.Root)...)
	claudeLine, claudeTracked, err := settleClaudeFile(ctx, p.Root)
	if err != nil {
		return nil, err
	}
	if claudeLine != "" {
		lines = append(lines, claudeLine)
	}
	if claudeTracked {
		publishPaths = append(publishPaths, "CLAUDE.md")
	}
	claudeWant := agenthooks.ClaudeHooks{Compact: p.Config.Claude.CompactHookEnabled(), Prompt: p.Config.Claude.PromptHookEnabled()}
	cursorStop := p.Config.Cursor.StopHookEnabled()
	codexWant := agenthooks.CodexHooks{Compact: p.Config.Codex.CompactHookEnabled(), Prompt: p.Config.Codex.PromptHookEnabled()}
	for _, h := range []struct {
		path, agent, line string
		sync              func() (bool, error)
	}{
		{agenthooks.ClaudeSettingsPath, "Claude Code", claudeHooksLine(claudeWant), func() (bool, error) { return agenthooks.SyncClaude(p.Root, claudeWant) }},
		{agenthooks.CursorHooksPath, "Cursor", cursorHookLine(cursorStop), func() (bool, error) { return agenthooks.SyncCursor(p.Root, cursorStop) }},
		{agenthooks.CodexHooksPath, "Codex", codexHooksLine(codexWant), func() (bool, error) { return agenthooks.SyncCodex(p.Root, codexWant) }},
	} {
		if newer != "" {
			break
		}
		status, _ := git.Run(ctx, p.Root, "status", "--porcelain", "--", h.path)
		switch changed, err := h.sync(); {
		case err != nil:
			lines = append(lines, fmt.Sprintf("⚠️ Could not update mem's %s hooks: %v. Tell the user; fix the file, and the next onboard installs the hooks.", h.agent, err))
		case changed:
			switch {
			case settingsIgnored(ctx, p.Root, h.path):
				lines = append(lines, h.line+" .gitignore keeps it out of Git, so it stays on this machine; onboard installs it in every checkout.")
			case status != "":
				lines = append(lines, h.line+" It already had uncommitted edits, so commit it together with them.")
			default:
				lines = append(lines, h.line)
				publishPaths = append(publishPaths, h.path)
			}
		}
	}
	links, linkWarnings := templates.LinkSkills(p.Root)
	lines = append(lines, linkWarnings...)
	for _, link := range links {
		skill := filepath.ToSlash(templates.SkillPath(filepath.Base(link)))
		tracked, _ := git.Run(ctx, p.Root, "ls-files", "--", skill)
		switch {
		case settingsIgnored(ctx, p.Root, link):
			lines = append(lines, fmt.Sprintf("Linked %s to %s so Claude Code finds the skill. .gitignore keeps the link on this machine; onboard makes it in every checkout.", link, skill))
		case tracked == "":
			lines = append(lines, fmt.Sprintf("Linked %s to %s so Claude Code finds the skill. The skill is not committed yet: commit the link together with it.", link, skill))
		default:
			lines = append(lines, fmt.Sprintf("Linked %s to %s so Claude Code finds the skill.", link, skill))
			publishPaths = append(publishPaths, link)
		}
	}
	// The protection hooks go in before onboard's first commit, so a fresh clone is guarded from the start.
	hookLines, err := hooks.Sync(ctx, p)
	if err != nil {
		return nil, err
	}
	lines = append(lines, hookLines...)
	if len(publishPaths) > 0 {
		lines = append(lines, publish(ctx, p, online, checkpoint.ProjectFilesCommit, publishPaths...))
	}
	return lines, nil
}

// restoreAgents brings back an AGENTS.md that is missing from the working tree, without which onboard could print no
// context at all: the committed file where Git has one, else a new one with mem's instructions.
func restoreAgents(ctx context.Context, p project.Project) (text, line string, err error) {
	if _, err := git.Run(ctx, p.Root, "checkout", "HEAD", "--", "AGENTS.md"); err == nil {
		text, err := readAgents(p)
		return text, "⚠️ AGENTS.md was missing from the working tree, so mem restored it from the last commit. Tell the user.", err
	}
	text, err = agentsmd.Install("", buildinfo.Version, instructionKind(p.Config))
	if err != nil {
		return "", "", err
	}
	return text, "⚠️ AGENTS.md was missing and Git no longer has it, so mem wrote a new one with its instructions. The project's memories and own notes were in the old file: find them with `git log --oneline -- AGENTS.md`. Tell the user; commit the new file once they are back.", writeAgents(p, text)
}

var templatePaths = []string{"AGENTS.md", ".agents/skills", ".claude/skills", ".mem/docs", templates.LockPath, ".mem/config.toml"}

// syncTemplates brings the project's template items up to date and publishes
// the result, unless those paths already had uncommitted edits.
func syncTemplates(ctx context.Context, p *project.Project, pull bool) ([]string, error) {
	if len(p.Config.Templates.Use) == 0 {
		return nil, nil
	}
	lib, warning, err := openTemplates(ctx, *p, pull)
	if err != nil {
		return []string{fmt.Sprintf("⚠️ Could not open the template library: %v. Template items were not synced.", err)}, nil
	}
	var lines []string
	if warning != "" {
		lines = append(lines, "⚠️ "+warning)
	}
	dirty, _ := git.Run(ctx, p.Root, append([]string{"status", "--porcelain", "--"}, templatePaths...)...)
	res, err := templates.Sync(p, lib)
	if err != nil {
		// A mistake in the library, such as a template that was renamed there, must not stop onboard or sync in
		// every project that uses it.
		return append(lines, fmt.Sprintf("⚠️ Template items were not synced: %v. Tell the user; the template library or [templates] in .mem/config.toml needs fixing.", err)), nil
	}
	todoLines, todoPaths, err := conventionTodos(*p, res.Memories)
	if err != nil {
		return nil, err
	}
	changeLines, changePaths, err := changeTodos(*p, res.Changes)
	if err != nil {
		return nil, err
	}
	todoLines, todoPaths = append(todoLines, changeLines...), append(todoPaths, changePaths...)
	// A path .gitignore keeps out of Git, as some projects do with .claude/, cannot be committed and would fail
	// the commit of everything else.
	res.Paths = slices.DeleteFunc(res.Paths, func(path string) bool { return settingsIgnored(ctx, p.Root, path) })
	res.Paths = append(res.Paths, todoPaths...)
	lines = append(lines, res.Lines...)
	lines = append(lines, todoLines...)
	switch {
	case len(res.Paths) == 0:
	case dirty != "":
		lines = append(lines, fmt.Sprintf("These paths already had uncommitted edits, so nothing was committed: commit the template changes (%s) together with them.", strings.Join(res.Paths, ", ")))
	default:
		lines = append(lines, publish(ctx, *p, pull, "Sync template items", res.Paths...))
	}
	return lines, nil
}

func hasWarning(lines []string) bool {
	for _, line := range lines {
		if strings.HasPrefix(line, "⚠️") {
			return true
		}
	}
	return false
}

// afterUpdates refreshes the ahead/behind counts and the unpushed nudge, since
// publishing updates may have pushed commits that were local during the sync.
func afterUpdates(ctx context.Context, p project.Project, r converge.Report) converge.Report {
	stale := converge.Unpushed(r)
	fresh := converge.Local(ctx, p)
	r.Ahead, r.Behind = fresh.Ahead, fresh.Behind
	nudges := r.Nudges[:0:0]
	for _, line := range r.Nudges {
		if line != stale {
			nudges = append(nudges, line)
		}
	}
	if line := converge.Unpushed(r); line != "" {
		nudges = append(nudges, line)
	}
	r.Nudges = nudges
	return r
}

// claudeHooksLine describes mem's Claude Code hooks after onboard changed them.
func claudeHooksLine(want agenthooks.ClaudeHooks) string {
	return contextHooksLine("Claude Code", agenthooks.ClaudeSettingsPath, "claude", want.Compact, want.Prompt)
}

// codexHooksSummary describes mem's Codex hooks where init and import list the files they wrote.
const codexHooksSummary = "Codex hooks for context after compaction and work-log nudges; Codex runs them in a trusted project once each user approves them in /hooks, in every checkout"

// codexHooksLine describes mem's Codex hooks after onboard changed them. Codex skips a new or changed project hook
// until each user approves it, so the line says how.
func codexHooksLine(want agenthooks.CodexHooks) string {
	line := contextHooksLine("Codex", agenthooks.CodexHooksPath, "codex", want.Compact, want.Prompt)
	if want.Compact || want.Prompt {
		line += " Tell the user that Codex runs them only in a trusted project, once each Codex user approves them in Codex's /hooks. Codex asks for that approval once in each checkout or worktree."
	}
	return line
}

// contextHooksLine describes an agent's compaction and prompt hooks, naming the [section] setting of each one that is off.
func contextHooksLine(agent, path, section string, compact, prompt bool) string {
	var on, off []string
	for _, h := range []struct {
		enabled   bool
		name, key string
	}{{compact, "the compaction catch-up", "compact_hook"}, {prompt, "the work-log nudge at each user message", "prompt_hook"}} {
		if h.enabled {
			on = append(on, h.name)
		} else {
			off = append(off, fmt.Sprintf("%s ([%s] %s = false)", h.name, section, h.key))
		}
	}
	line := "Updated mem's " + agent + " hooks in " + path
	if len(on) > 0 {
		line += ": " + strings.Join(on, " and ")
	}
	if len(off) > 0 {
		line += "; turned off: " + strings.Join(off, " and ")
	}
	return line + "."
}

// cursorHookLine describes mem's Cursor hook after onboard changed it.
func cursorHookLine(stop bool) string {
	line := "Updated mem's Cursor hook in " + agenthooks.CursorHooksPath
	if !stop {
		return line + "; turned off: the work-log follow-up when a turn ends ([cursor] stop_hook = false)."
	}
	return line + ": the work-log follow-up when a turn ends."
}

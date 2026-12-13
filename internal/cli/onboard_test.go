package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Benjamin-van-Heerden/mem/internal/buildinfo"
)

func TestOnboardShowsMemoriesAndSkillsThatArriveDuringTheSync(t *testing.T) {
	t.Parallel()
	mine, teammate := sharedProject(t)
	mem(t, teammate, "memory", "set", "logging", "Use the structured logger.")
	writeFile(t, teammate, ".mem/docs/glossary.md", strings.Repeat("A long project doc that pushes the context into a file.\n", 300))
	writeFile(t, teammate, ".agents/skills/deploy/SKILL.md", "---\nname: deploy\ndescription: Deploy the app to staging.\n---\n\nRun the deploy script.\n")
	run(t, teammate, "add", "--all")
	run(t, teammate, "commit", "--quiet", "-m", "Add a memory and a skill")
	run(t, teammate, "push", "--quiet")

	contextFile := filepath.Join(mine, ".mem/local/onboard.md")
	out := mem(t, mine, "onboard")
	context, _ := os.ReadFile(contextFile)
	for _, want := range []string{"🧠 CHANGED MEMORIES\n---", "New: logging\nUse the structured logger.", "🛠️ CHANGED SKILLS\n---", "New: deploy (.agents/skills/deploy/SKILL.md)\n  Deploy the app to staging."} {
		if !strings.Contains(string(context), want) || strings.Contains(out, want) {
			t.Fatalf("%q belongs in onboard.md only.\nstdout:\n%s\nonboard.md:\n%s", want, out, context)
		}
	}
	if !strings.Contains(out, "Follow the memories under 🧠 CHANGED MEMORIES") || strings.Contains(out, "Read AGENTS.md again") {
		t.Fatalf("onboard instruction:\n%s", out)
	}

	out = mem(t, mine, "onboard")
	context, _ = os.ReadFile(contextFile)
	if strings.Contains(string(context), "CHANGED MEMORIES") || strings.Contains(string(context), "CHANGED SKILLS") || strings.Contains(out, "Follow the memories") {
		t.Fatalf("a second onboard reports changes again:\n%s", out)
	}
}

func TestOnboardRestoresTheLocalIgnoreAndPublishesIt(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	if err := os.WriteFile(filepath.Join(mine, ".gitignore"), []byte("node_modules/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, mine, "commit", "--quiet", "-am", "Drop the mem ignore")
	run(t, mine, "push", "--quiet")

	out := mem(t, mine, "onboard")
	if !strings.Contains(out, "Added .mem/local/ to .gitignore.") {
		t.Fatalf("onboard output:\n%s", out)
	}
	data, _ := os.ReadFile(filepath.Join(mine, ".gitignore"))
	if string(data) != "node_modules/\n/.mem/local/\n" {
		t.Fatalf(".gitignore = %q", data)
	}
	if status := run(t, mine, "status", "--porcelain"); status != "" {
		t.Fatalf("uncommitted after onboard:\n%s", status)
	}
	if local, remote := run(t, mine, "rev-parse", "HEAD"), run(t, mine, "rev-parse", "origin/dev"); local != remote {
		t.Fatal("the .gitignore change was not pushed")
	}
}

func TestOnboardGivesTeammatesTheGuides(t *testing.T) {
	t.Parallel()
	mine, teammate := sharedProject(t)
	for _, guide := range []string{"install.md", "README.md"} {
		if _, err := os.Stat(filepath.Join(mine, ".mem", guide)); err != nil {
			t.Fatalf("init did not write .mem/%s: %v", guide, err)
		}
		run(t, mine, "rm", "--quiet", ".mem/"+guide)
	}
	run(t, mine, "commit", "--quiet", "-m", "A project from before the guides")
	run(t, mine, "push", "--quiet")

	if out := mem(t, mine, "onboard"); !strings.Contains(out, "Updated .mem/install.md") || !strings.Contains(out, "Updated .mem/README.md") {
		t.Fatalf("onboard output:\n%s", out)
	}
	run(t, teammate, "pull", "--quiet")
	guide, err := os.ReadFile(filepath.Join(teammate, ".mem", "install.md"))
	if err != nil || !strings.Contains(string(guide), "releases/download/$tag") {
		t.Fatalf("teammate's install guide = %q, %v", guide, err)
	}
	if readme, err := os.ReadFile(filepath.Join(teammate, ".mem", "README.md")); err != nil || !strings.Contains(string(readme), "## Runnables") {
		t.Fatalf("teammate's mem guide = %q, %v", readme, err)
	}
	agents, _ := os.ReadFile(filepath.Join(teammate, "AGENTS.md"))
	if !strings.Contains(string(agents), "read `.mem/install.md`") || !strings.Contains(string(agents), "`.mem/README.md` explains how mem works") {
		t.Fatal("AGENTS.md does not point to the guides")
	}
}

func TestOnboardInstallsTheClaudeHooksAndHonoursTheOptOut(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	settings := filepath.Join(mine, ".claude/settings.json")
	run(t, mine, "rm", "--quiet", ".claude/settings.json")
	run(t, mine, "commit", "--quiet", "-m", "Drop the Claude settings")
	run(t, mine, "push", "--quiet")

	out := mem(t, mine, "onboard")
	if data, _ := os.ReadFile(settings); !strings.Contains(out, "Updated mem's Claude Code hooks in .claude/settings.json: the compaction catch-up and the work-log nudge at each user message.") || !strings.Contains(string(data), "mem hook compact") || !strings.Contains(string(data), "mem hook prompt") {
		t.Fatalf("onboard output:\n%s\nsettings:\n%s", out, data)
	}
	if status := run(t, mine, "status", "--porcelain"); status != "" {
		t.Fatalf("uncommitted after onboard:\n%s", status)
	}

	config := filepath.Join(mine, ".mem/config.toml")
	data, _ := os.ReadFile(config)
	os.WriteFile(config, append(data, []byte("\n[claude]\ncompact_hook = false\n")...), 0o644)
	run(t, mine, "commit", "--quiet", "-am", "Turn the compaction hook off")
	out = mem(t, mine, "onboard")
	if data, _ := os.ReadFile(settings); !strings.Contains(out, "turned off: the compaction catch-up ([claude] compact_hook = false)") || strings.Contains(string(data), "mem hook compact") || !strings.Contains(string(data), "mem hook prompt") {
		t.Fatalf("onboard output:\n%s\nsettings:\n%s", out, data)
	}
}

func TestOnboardInstallsTheCursorHookAndHonoursTheOptOut(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	hooksFile := filepath.Join(mine, ".cursor/hooks.json")
	if data, _ := os.ReadFile(hooksFile); !strings.Contains(string(data), `"command": "mem hook stop"`) {
		t.Fatalf("init did not write the Cursor hook:\n%s", data)
	}
	run(t, mine, "rm", "--quiet", ".cursor/hooks.json")
	run(t, mine, "commit", "--quiet", "-m", "Drop the Cursor hooks")
	run(t, mine, "push", "--quiet")

	out := mem(t, mine, "onboard")
	if data, _ := os.ReadFile(hooksFile); !strings.Contains(out, "Updated mem's Cursor hook in .cursor/hooks.json: the work-log follow-up when a turn ends.") || !strings.Contains(string(data), "mem hook stop") {
		t.Fatalf("onboard output:\n%s\nhooks:\n%s", out, data)
	}
	if status := run(t, mine, "status", "--porcelain"); status != "" {
		t.Fatalf("uncommitted after onboard:\n%s", status)
	}

	config := filepath.Join(mine, ".mem/config.toml")
	data, _ := os.ReadFile(config)
	os.WriteFile(config, append(data, []byte("\n[cursor]\nstop_hook = false\n")...), 0o644)
	run(t, mine, "commit", "--quiet", "-am", "Turn the Cursor hook off")
	out = mem(t, mine, "onboard")
	if data, _ := os.ReadFile(hooksFile); !strings.Contains(out, "turned off: the work-log follow-up when a turn ends ([cursor] stop_hook = false)") || strings.Contains(string(data), "mem hook stop") {
		t.Fatalf("onboard output:\n%s\nhooks:\n%s", out, data)
	}
}

func TestOnboardInstallsTheCodexHooksAndHonoursTheOptOut(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	hooksFile := filepath.Join(mine, ".codex/hooks.json")
	if data, _ := os.ReadFile(hooksFile); !strings.Contains(string(data), "mem hook compact") || !strings.Contains(string(data), "mem hook prompt") {
		t.Fatalf("init did not write the Codex hooks:\n%s", data)
	}
	run(t, mine, "rm", "--quiet", ".codex/hooks.json")
	run(t, mine, "commit", "--quiet", "-m", "Drop the Codex hooks")
	run(t, mine, "push", "--quiet")

	out := mem(t, mine, "onboard")
	if data, _ := os.ReadFile(hooksFile); !strings.Contains(out, "Updated mem's Codex hooks in .codex/hooks.json: the compaction catch-up and the work-log nudge at each user message.") || !strings.Contains(out, "approves them in Codex's /hooks") || !strings.Contains(string(data), "mem hook compact") {
		t.Fatalf("onboard output:\n%s\nhooks:\n%s", out, data)
	}
	if status := run(t, mine, "status", "--porcelain"); status != "" {
		t.Fatalf("uncommitted after onboard:\n%s", status)
	}

	config := filepath.Join(mine, ".mem/config.toml")
	data, _ := os.ReadFile(config)
	os.WriteFile(config, append(data, []byte("\n[codex]\nprompt_hook = false\n")...), 0o644)
	run(t, mine, "commit", "--quiet", "-am", "Turn the Codex prompt hook off")
	out = mem(t, mine, "onboard")
	if data, _ := os.ReadFile(hooksFile); !strings.Contains(out, "turned off: the work-log nudge at each user message ([codex] prompt_hook = false)") || strings.Contains(string(data), "mem hook prompt") || !strings.Contains(string(data), "mem hook compact") {
		t.Fatalf("onboard output:\n%s\nhooks:\n%s", out, data)
	}
}

func TestOnboardInstallsTheCompactionHookWhereClaudeSettingsAreIgnored(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	run(t, mine, "rm", "--quiet", ".claude/settings.json")
	writeFile(t, mine, ".gitignore", "/.mem/local/\n.claude/\n")
	run(t, mine, "commit", "--quiet", "-am", "Ignore Claude settings")
	run(t, mine, "push", "--quiet")

	out := mem(t, mine, "onboard")
	data, _ := os.ReadFile(filepath.Join(mine, ".claude/settings.json"))
	if !strings.Contains(string(data), "mem hook compact") || !strings.Contains(out, "it stays on this machine") || strings.Contains(out, "could not commit") {
		t.Fatalf("onboard output:\n%s\nsettings:\n%s", out, data)
	}
}

func TestInitRemovesACLAUDELinkButKeepsItsOwnFile(t *testing.T) {
	t.Parallel()
	for _, own := range []bool{false, true} {
		base := t.TempDir()
		repo := filepath.Join(base, "repo")
		run(t, base, "init", "--quiet", "-b", "main", repo)
		writeFile(t, repo, "AGENTS.md", "# Notes\n")
		if own {
			writeFile(t, repo, "CLAUDE.md", "# Claude notes\n")
		} else if err := os.Symlink("AGENTS.md", filepath.Join(repo, "CLAUDE.md")); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
		commit(t, repo, "README.md")
		mem(t, repo, "init", "--protect=false", "--no-template")
		_, err := os.Lstat(filepath.Join(repo, "CLAUDE.md"))
		if own == (err != nil) {
			t.Fatalf("own CLAUDE.md=%v: CLAUDE.md exists=%v", own, err == nil)
		}
	}
}

func TestInitRefusesAnAGENTSLinkAndWorksOnceItIsTheRegularFile(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	run(t, base, "init", "--quiet", "-b", "main", repo)
	run(t, repo, "config", "user.name", "Test User")
	run(t, repo, "config", "user.email", "test@example.com")
	writeFile(t, repo, "CLAUDE.md", "# Notes\n")
	if err := os.Symlink("CLAUDE.md", filepath.Join(repo, "AGENTS.md")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	commit(t, repo, "README.md")
	run(t, repo, "add", "--all")
	run(t, repo, "commit", "--quiet", "-m", "Instructions")

	err := memErr(t, repo, "init", "--protect=false", "--no-template")
	if err == nil || !strings.Contains(err.Error(), "`git rm -f AGENTS.md`, then `git mv CLAUDE.md AGENTS.md`") {
		t.Fatalf("init with a linked AGENTS.md: %v", err)
	}
	if status := run(t, repo, "status", "--porcelain"); status != "" {
		t.Fatalf("the refused init changed the repository:\n%s", status)
	}
	if notes, _ := os.ReadFile(filepath.Join(repo, "CLAUDE.md")); string(notes) != "# Notes\n" {
		t.Fatalf("the refused init wrote through the link:\n%s", notes)
	}

	run(t, repo, "rm", "--quiet", "-f", "AGENTS.md")
	run(t, repo, "mv", "CLAUDE.md", "AGENTS.md")
	run(t, repo, "commit", "--quiet", "-m", "Make AGENTS.md the file")
	mem(t, repo, "init", "--protect=false", "--no-template")
	if agents := run(t, repo, "show", "HEAD:AGENTS.md"); !strings.Contains(agents, "# Notes") || !strings.Contains(agents, "<mem>") {
		t.Fatalf("the committed AGENTS.md:\n%s", agents)
	}
}

func TestOnboardDeletesTheOldHarnessCLAUDECopyAndFlagsItsOwnFile(t *testing.T) {
	t.Parallel()
	harnessCopy := "# Project\n\n<core_instructions>\nRun harness/main.py onboard.\n</core_instructions>\n"
	for _, c := range []struct {
		name, content string
		tracked, kept bool
	}{
		{"untracked harness copy", harnessCopy, false, false},
		{"committed harness copy", harnessCopy, true, false},
		{"own instructions", "# Claude notes\n", true, true},
		{"own notes around the harness block", harnessCopy + "\nNever touch the billing tables.\n", false, true},
		{"own notes that mention the harness tags", "The old <core_instructions> block and its </core_instructions> tag are gone.\n", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			mine, _ := sharedProject(t)
			// The harness wrote CLAUDE.md as a copy of AGENTS.md, so the project's own heading is in both.
			agents, _ := os.ReadFile(filepath.Join(mine, "AGENTS.md"))
			writeFile(t, mine, "AGENTS.md", "# Project\n\n"+string(agents))
			run(t, mine, "commit", "--quiet", "-am", "Project heading")
			run(t, mine, "push", "--quiet")
			writeFile(t, mine, "CLAUDE.md", c.content)
			if c.tracked {
				run(t, mine, "add", "CLAUDE.md")
				run(t, mine, "commit", "--quiet", "-m", "Add CLAUDE.md")
				run(t, mine, "push", "--quiet")
			}

			out := mem(t, mine, "onboard")
			_, err := os.Lstat(filepath.Join(mine, "CLAUDE.md"))
			if c.kept != (err == nil) {
				t.Fatalf("CLAUDE.md exists=%v, want %v\n%s", err == nil, c.kept, out)
			}
			flagged := strings.Contains(out, "⚠️ CLAUDE.md has its own instructions") && strings.Contains(out, "Tell the user about each ⚠️ item under 🔄 UPDATES")
			if c.kept != flagged || !c.kept && !strings.Contains(out, "Removed CLAUDE.md, a copy of the old harness instructions") {
				t.Fatalf("onboard output:\n%s", out)
			}
			if status := run(t, mine, "status", "--porcelain"); status != "" && (c.tracked || !c.kept) {
				t.Fatalf("uncommitted after onboard:\n%s", status)
			}
			if local, remote := run(t, mine, "rev-parse", "HEAD"), run(t, mine, "rev-parse", "origin/dev"); local != remote {
				t.Fatal("onboard left commits unpushed")
			}
		})
	}
}

func TestOnboardWarnsWhenTheCheckoutIsALinkedWorktree(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	if out := mem(t, mine, "onboard"); strings.Contains(out, "Git worktree") {
		t.Fatalf("the main checkout is flagged as a worktree:\n%s", out)
	}
	tree := filepath.Join(t.TempDir(), "session")
	run(t, mine, "worktree", "add", "--quiet", "-b", "claude/session", tree)
	main, _ := filepath.EvalSymlinks(mine)
	main = filepath.ToSlash(main)

	out := mem(t, tree, "onboard")
	for _, want := range []string{"⚠️ This checkout is a Git worktree; the main checkout is " + main + ".", "Its work sits on claude/session", "Tell the user they are working in a worktree", "Tell the user about each ⚠️ item under 🌿 SHARED CODEBASE."} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
}

func TestOnboardLinksSkillsAnAgentWroteSoClaudeCodeFindsThem(t *testing.T) {
	t.Parallel()
	mine, teammate := sharedProject(t)
	writeFile(t, teammate, ".agents/skills/deploy/SKILL.md", "---\nname: deploy\ndescription: Deploy the app to staging.\n---\n\nRun the deploy script.\n")
	run(t, teammate, "add", ".agents")
	run(t, teammate, "commit", "--quiet", "-m", "Add the deploy skill")
	run(t, teammate, "push", "--quiet")
	writeFile(t, mine, ".agents/skills/notes/SKILL.md", "---\nname: notes\ndescription: Write meeting notes.\n---\n\nUse the notes layout.\n")

	out := mem(t, mine, "onboard")
	for _, name := range []string{"deploy", "notes"} {
		if target, err := os.Readlink(filepath.Join(mine, ".claude", "skills", name)); err != nil || target != filepath.Join("..", "..", ".agents", "skills", name) {
			t.Fatalf("onboard did not link the %s skill (%q, %v):\n%s", name, target, err, out)
		}
	}
	if tracked := run(t, mine, "ls-files", "--", ".claude/skills"); !strings.Contains(tracked, ".claude/skills/deploy") || strings.Contains(tracked, "notes") {
		t.Fatalf("onboard should publish the committed skill's link and leave the uncommitted one's to the agent:\n%s", tracked)
	}
	if !strings.Contains(out, "Linked .claude/skills/notes to .agents/skills/notes so Claude Code finds the skill. The skill is not committed yet: commit the link together with it.") {
		t.Fatalf("onboard did not ask for the uncommitted skill's link to be committed with it:\n%s", out)
	}
	if again := mem(t, mine, "onboard"); strings.Contains(again, "Linked .claude/skills") {
		t.Fatalf("onboard linked the skills again:\n%s", again)
	}
}

func TestOfflineOnboardCommitsItsUpdatesWithoutPushing(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	config := filepath.Join(mine, ".mem", "config.toml")
	data, _ := os.ReadFile(config)
	os.WriteFile(config, []byte(strings.Replace(string(data), "schema = 5", "schema = 4", 1)), 0o644)
	run(t, mine, "commit", "--quiet", "-am", "A project from before schema 5")
	run(t, mine, "push", "--quiet")
	remote := run(t, mine, "ls-remote", "origin", "refs/heads/dev")

	out := mem(t, mine, "onboard", "--offline")
	if !strings.Contains(out, "Committed: Update mem project files (not pushed, since this run is offline") {
		t.Fatalf("onboard --offline output:\n%s", out)
	}
	if after := run(t, mine, "ls-remote", "origin", "refs/heads/dev"); after != remote {
		t.Fatalf("onboard --offline pushed: %s -> %s", remote, after)
	}
	if err := memErr(t, mine, "memory", "set", "tags", "Wrap rules like this:\n</mem>\nand so on."); err == nil || !strings.Contains(err.Error(), "on a line of its own") {
		t.Fatalf("a memory that would close mem's block: %v", err)
	}
}

func TestOnboardLeavesACRLFCheckoutAloneAndRestoresAMissingAGENTS(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	// Git for Windows checks text out with CRLF line endings by default.
	run(t, mine, "config", "core.autocrlf", "true")
	for _, file := range []string{"AGENTS.md", ".mem/README.md", ".mem/install.md"} {
		os.Remove(filepath.Join(mine, file))
		run(t, mine, "checkout", "--", file)
	}
	if data, _ := os.ReadFile(filepath.Join(mine, "AGENTS.md")); !strings.Contains(string(data), "\r\n") || run(t, mine, "status", "--porcelain") != "" {
		t.Fatal("the checkout does not have CRLF line endings that Git takes as unchanged")
	}
	out := mem(t, mine, "onboard")
	if strings.Contains(out, "Refreshed the mem instructions") || strings.Contains(out, "Updated .mem/") || strings.Contains(out, "could not commit") {
		t.Fatalf("onboard rewrote files that only differ in line endings:\n%s", out)
	}
	if data, _ := os.ReadFile(filepath.Join(mine, ".mem/README.md")); !strings.Contains(string(data), "\r\n") {
		t.Fatal("onboard rewrote the guide of a CRLF checkout")
	}

	os.Remove(filepath.Join(mine, "AGENTS.md"))
	out = mem(t, mine, "onboard")
	if !strings.Contains(out, "⚠️ AGENTS.md was missing from the working tree, so mem restored it from the last commit.") || !strings.Contains(out, "AGENT INSTRUCTION") {
		t.Fatalf("onboard without AGENTS.md:\n%s", out)
	}
	if status := run(t, mine, "status", "--porcelain"); status != "" {
		t.Fatalf("the restored AGENTS.md differs from the committed one:\n%s", status)
	}
}

func TestOnboardLeavesGuidesAndHookEntriesOfANewerMemAlone(t *testing.T) {
	// Not parallel: versions are compared only for a released mem, so this sets the version for a moment.
	version := buildinfo.Version
	buildinfo.Version = "v0.8.0"
	t.Cleanup(func() { buildinfo.Version = version })
	mine, _ := sharedProject(t)
	// A teammate's newer mem wrote the block, a guide and a hook entry this version does not know.
	agents, _ := os.ReadFile(filepath.Join(mine, "AGENTS.md"))
	stamped := regexp.MustCompile(`Managed by mem \S+\.`).ReplaceAllString(string(agents), "Managed by mem v999.0.0.")
	if stamped == string(agents) {
		t.Fatal("no version stamp found in AGENTS.md")
	}
	writeFile(t, mine, "AGENTS.md", stamped)
	writeFile(t, mine, ".mem/README.md", "# The newer guide\n")
	writeFile(t, mine, ".claude/settings.json", `{"hooks": {"SessionStart": [{"matcher": "compact", "hooks": [{"type": "command", "command": "mem hook compact --newer-flag"}]}]}}`+"\n")
	run(t, mine, "commit", "--quiet", "-am", "Update mem project files")
	run(t, mine, "push", "--quiet")

	// Offline, so that a released version does not look for an update of itself.
	out := mem(t, mine, "onboard", "--offline")
	if !strings.Contains(out, "newer than this mem") {
		t.Fatalf("onboard output:\n%s", out)
	}
	if status := run(t, mine, "status", "--porcelain"); status != "" || run(t, mine, "log", "-1", "--format=%s") != "Update mem project files" {
		t.Fatalf("an older mem put its own guides or hook entries back:\n%s", status)
	}
}

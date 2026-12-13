package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Benjamin-van-Heerden/mem/internal/project"
)

func TestEnsureBranchesTracksRemoteCreatesMissingPublishesAndSwitches(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	run(t, base, "init", "--quiet", "--bare", remote)
	other := filepath.Join(base, "other")
	run(t, base, "init", "--quiet", "-b", "main", other)
	commit(t, other, "base.txt")
	run(t, other, "remote", "add", "origin", remote)
	run(t, other, "push", "--quiet", "origin", "main")
	run(t, other, "switch", "--quiet", "-c", "dev")
	commit(t, other, "teammate.txt")
	run(t, other, "push", "--quiet", "origin", "dev")

	mine := filepath.Join(base, "mine")
	run(t, base, "clone", "--quiet", "-b", "main", remote, mine)
	if err := os.WriteFile(filepath.Join(mine, "wip.txt"), []byte("uncommitted\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	g := project.GitConfig{Remote: "origin", Development: "dev", Staging: "test", Production: "main"}
	if _, err := ensureBranches(context.Background(), mine, g); err != nil {
		t.Fatal(err)
	}

	if got := run(t, mine, "branch", "--show-current"); got != "dev" {
		t.Fatalf("current branch = %s, want dev", got)
	}
	if got, want := run(t, mine, "rev-parse", "dev"), run(t, other, "rev-parse", "dev"); got != want {
		t.Fatalf("dev = %s, want the teammate's %s", got, want)
	}
	if got, want := run(t, mine, "rev-parse", "test"), run(t, mine, "rev-parse", "main"); got != want {
		t.Fatalf("test = %s, want main %s", got, want)
	}
	if got := run(t, mine, "rev-parse", "--abbrev-ref", "test@{upstream}"); got != "origin/test" {
		t.Fatalf("test upstream = %s", got)
	}
	if _, err := os.Stat(filepath.Join(mine, "wip.txt")); err != nil {
		t.Fatalf("uncommitted file lost: %v", err)
	}
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func commit(t *testing.T, dir, file string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(file+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", file)
	run(t, dir, "commit", "--quiet", "-m", file)
}

func TestEnsureBranchesStartsAnEmptyCloneWithAnEmptyCommit(t *testing.T) {
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	run(t, base, "init", "--quiet", "--bare", remote)
	mine := filepath.Join(base, "mine")
	run(t, base, "clone", "--quiet", remote, mine)
	if err := os.WriteFile(filepath.Join(mine, "staged.txt"), []byte("staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, mine, "add", "staged.txt")

	g := project.GitConfig{Remote: "origin", Development: "dev", Staging: "test", Production: "main"}
	lines, err := ensureBranches(context.Background(), mine, g)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(strings.Join(lines, "\n"), "empty first commit on main") {
		t.Fatalf("lines do not report the first commit:\n%s", strings.Join(lines, "\n"))
	}
	if got := run(t, mine, "branch", "--show-current"); got != "dev" {
		t.Fatalf("current branch = %s, want dev", got)
	}
	if got := run(t, mine, "rev-list", "--count", "main"); got != "1" {
		t.Fatalf("main has %s commits, want 1", got)
	}
	if got := run(t, mine, "ls-tree", "main"); got != "" {
		t.Fatalf("first commit is not empty: %s", got)
	}
	for _, branch := range []string{"main", "test", "dev"} {
		if got, want := run(t, remote, "rev-parse", branch), run(t, mine, "rev-parse", "main"); got != want {
			t.Fatalf("remote %s = %s, want %s", branch, got, want)
		}
	}
	if got := run(t, mine, "diff", "--cached", "--name-only"); got != "staged.txt" {
		t.Fatalf("staged files = %q, want staged.txt still staged", got)
	}
}

func TestInitCommitsAndPushesItsSetupExceptFilesWithEdits(t *testing.T) {
	t.Parallel()
	for _, edited := range []bool{false, true} {
		base := t.TempDir()
		remote := filepath.Join(base, "remote.git")
		run(t, base, "init", "--quiet", "--bare", "-b", "main", remote)
		mine := filepath.Join(base, "mine")
		run(t, base, "clone", "--quiet", remote, mine)
		run(t, mine, "config", "user.name", "Test User")
		run(t, mine, "config", "user.email", "test@example.com")
		writeFile(t, mine, "AGENTS.md", "# Notes\n")
		run(t, mine, "add", "AGENTS.md")
		run(t, mine, "commit", "--quiet", "-m", "Notes")
		run(t, mine, "push", "--quiet", "origin", "HEAD:main")
		if edited {
			writeFile(t, mine, "AGENTS.md", "# Notes\n\nStill writing.\n")
		}

		out := mem(t, mine, "init", "--protect=false", "--no-template")

		if got, want := run(t, remote, "rev-parse", "dev"), run(t, mine, "rev-parse", "dev"); got != want {
			t.Fatalf("edited=%v: remote dev = %s, want the local setup commit %s", edited, got, want)
		}
		if got := run(t, mine, "log", "-1", "--format=%s"); got != "Set up mem" {
			t.Fatalf("edited=%v: last commit = %q", edited, got)
		}
		if committed := run(t, mine, "ls-files", ".mem/config.toml", ".mem/README.md", ".gitignore", ".claude/settings.json"); strings.Count(committed, "\n") != 3 {
			t.Fatalf("edited=%v: committed setup files:\n%s", edited, committed)
		}
		status := run(t, mine, "status", "--porcelain")
		if !edited {
			if status != "" || strings.Contains(out, "uncommitted") || !strings.Contains(out, `Committed "Set up mem" on dev and pushed it`) {
				t.Fatalf("status %q, init output:\n%s", status, out)
			}
			writeFile(t, mine, "notes.txt", "new\n")
			if onboard := mem(t, mine, "onboard", "--offline"); !strings.Contains(onboard, "Uncommitted changes: yes") {
				t.Fatalf("onboard does not count an untracked file:\n%s", onboard)
			}
			continue
		}
		if status != "M AGENTS.md" || !strings.Contains(out, "AGENTS.md already had uncommitted edits, so init left it out of its commit.") || !strings.Contains(out, "Tell the user what init left uncommitted (AGENTS.md)") {
			t.Fatalf("status %q, init output:\n%s", status, out)
		}
		if agents, _ := os.ReadFile(filepath.Join(mine, "AGENTS.md")); !strings.Contains(string(agents), "Still writing.") || !strings.Contains(string(agents), "<mem>") {
			t.Fatalf("AGENTS.md lost the user's edit or the mem block:\n%s", agents)
		}
	}
}

func TestInitRefusesAProjectItCannotSetUpBeforeCreatingBranches(t *testing.T) {
	t.Parallel()
	for name, file := range map[string][2]string{
		"settings that are not JSON":       {".claude/settings.json", "{ not json"},
		"a mem block that is never closed": {"AGENTS.md", "# Notes\n\n<mem>\nold instructions\n"},
	} {
		base := t.TempDir()
		remote := filepath.Join(base, "remote.git")
		run(t, base, "init", "--quiet", "--bare", "-b", "main", remote)
		mine := filepath.Join(base, "mine")
		run(t, base, "clone", "--quiet", remote, mine)
		run(t, mine, "config", "user.name", "Test User")
		run(t, mine, "config", "user.email", "test@example.com")
		writeFile(t, mine, file[0], file[1])
		run(t, mine, "add", "--all")
		run(t, mine, "commit", "--quiet", "-m", "Project")
		run(t, mine, "push", "--quiet", "origin", "HEAD:main")

		err := memErr(t, mine, "init", "--protect=false", "--no-template")
		if err == nil || !strings.Contains(err.Error(), "nothing was changed") {
			t.Fatalf("%s: init = %v", name, err)
		}
		if branches := run(t, remote, "branch", "--format=%(refname:short)"); branches != "main" {
			t.Fatalf("%s: the refused init pushed branches: %s", name, branches)
		}
		if branch := run(t, mine, "branch", "--show-current"); branch != "main" || run(t, mine, "status", "--porcelain") != "" {
			t.Fatalf("%s: the refused init left the checkout on %s with changes", name, branch)
		}
	}
}

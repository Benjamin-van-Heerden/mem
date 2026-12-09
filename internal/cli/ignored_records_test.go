package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestInitAndOnboardWarnUntilAnIgnoreRuleNoLongerHidesRecords(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	run(t, base, "init", "--quiet", "--bare", "-b", "main", remote)
	mine := filepath.Join(base, "mine")
	run(t, base, "clone", "--quiet", remote, mine)
	run(t, mine, "config", "user.name", "Test User")
	run(t, mine, "config", "user.email", "test@example.com")
	// The rule a Node project keeps for its own log folder.
	writeFile(t, mine, ".gitignore", "logs\n")
	run(t, mine, "add", ".gitignore")
	run(t, mine, "commit", "--quiet", "-m", "Ignore logs")
	run(t, mine, "push", "--quiet", "origin", "HEAD:main")

	const warning = "⚠️ Git ignores .mem/logs/ (.gitignore:1:logs), so what mem writes there is never committed or shared."
	if out := mem(t, mine, "init", "--protect=false", "--no-template"); !strings.Contains(out, warning) {
		t.Fatalf("init does not warn about the rule:\n%s", out)
	}
	out := mem(t, mine, "onboard", "--offline")
	if !strings.Contains(out, warning) || !strings.Contains(out, "Tell the user about each ⚠️ item under 🔄 UPDATES") {
		t.Fatalf("onboard does not raise the rule:\n%s", out)
	}

	writeFile(t, mine, ".gitignore", "/logs\n/.mem/local/\n")
	run(t, mine, "commit", "--quiet", "-am", "Ignore only the top-level logs")
	if out := mem(t, mine, "onboard", "--offline"); strings.Contains(out, "Git ignores") {
		t.Fatalf("onboard still warns after the rule was anchored:\n%s", out)
	}
	mem(t, mine, "log", "new")
	fillLog(t, mine)
	mem(t, mine, "log", "commit")
	if tracked := run(t, mine, "ls-files", ".mem/logs"); tracked == "" {
		t.Fatal("the work log was not committed")
	}
}

func TestIgnoredRecordsGroupsPlacesUnderTheRuleThatHidesThem(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	writeFile(t, mine, ".gitignore", ".mem\n")

	lines := ignoredRecords(t.Context(), mine)
	// The config and the guides are already committed, so the rule no longer affects them.
	want := "⚠️ Git ignores .mem/structure.md, .mem/docs/, .mem/runnables/, .mem/specs/, .mem/todos/, .mem/logs/ (.gitignore:1:.mem)"
	if len(lines) != 1 || !strings.HasPrefix(lines[0], want) {
		t.Fatalf("lines = %q, want one starting with %q", lines, want)
	}
}

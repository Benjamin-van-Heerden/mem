package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// checksConfig adds a [checks] section to the project's config and publishes it.
func checksConfig(t *testing.T, root, commands string) {
	t.Helper()
	config := filepath.Join(root, ".mem", "config.toml")
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, append(data, []byte("\n[checks]\ncommands = "+commands+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, root, "commit", "--quiet", "-am", "Project checks")
	run(t, root, "push", "--quiet")
}

func TestCheckRunsChecksInOrderAndStopsAtTheFirstFailure(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	if out := mem(t, mine, "check"); !strings.Contains(out, "No checks are set") || !strings.Contains(out, "[checks]") {
		t.Fatalf("no checks set:\n%s", out)
	}

	checksConfig(t, mine, `['git status --short', 'git rev-parse HEAD']`)
	if out := mem(t, mine, "check"); !strings.Contains(out, "✔ git status --short") || !strings.Contains(out, "✔ git rev-parse HEAD") {
		t.Fatalf("passing checks:\n%s", out)
	}

	config, err := os.ReadFile(filepath.Join(mine, ".mem", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	before, _, _ := strings.Cut(string(config), "\n[checks]")
	writeFile(t, mine, ".mem/config.toml", before+"\n[checks]\ncommands = ['git nosuchcommand', 'git rev-parse HEAD']\n")
	cmd := New()
	var out strings.Builder
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"check", "--dir", mine})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "checks failed: git nosuchcommand") {
		t.Fatalf("a failing check returned %v", err)
	}
	if !strings.Contains(out.String(), "not a git command") || strings.Contains(out.String(), "rev-parse") {
		t.Fatalf("a failure should show its output and stop:\n%s", out.String())
	}
}

func TestPromotingToStagingRefusesWhenTheChecksFail(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	checksConfig(t, mine, `['git nosuchcommand']`)
	before := run(t, mine, "ls-remote", "origin", "refs/heads/test")
	if err := memErr(t, mine, "promote", "staging"); err == nil || !strings.Contains(err.Error(), "checks failed") {
		t.Fatalf("promote staging returned %v", err)
	}
	if after := run(t, mine, "ls-remote", "origin", "refs/heads/test"); after != before {
		t.Fatalf("staging moved from %s to %s", before, after)
	}
}

func TestPromotionRefusesChecksThatWouldNotTestThePromotedCommit(t *testing.T) {
	t.Parallel()
	mine, teammate := sharedProject(t)
	checksConfig(t, mine, "['git rev-parse HEAD']")
	staging := func() string { return run(t, mine, "ls-remote", "origin", "refs/heads/test") }
	before := staging()

	// A teammate's commit is on the remote and not in this checkout: the checks would pass for a commit they never saw.
	run(t, teammate, "pull", "--quiet")
	commit(t, teammate, "theirs.go")
	run(t, teammate, "push", "--quiet")
	if err := memErr(t, mine, "promote", "staging"); err == nil || !strings.Contains(err.Error(), "not at") || !strings.Contains(err.Error(), "run `mem sync`") {
		t.Fatalf("promoting from a stale checkout: %v", err)
	}
	mem(t, mine, "sync")

	// A file that was never committed can make the checks pass without being part of the release.
	writeFile(t, mine, "forgotten.go", "package forgotten\n")
	for _, command := range []string{"promote", "deploy"} {
		args := []string{command}
		if command == "promote" {
			args = append(args, "staging")
		}
		if err := memErr(t, mine, args...); err == nil || !strings.Contains(err.Error(), "uncommitted changes (forgotten.go)") {
			t.Fatalf("%s with an uncommitted file: %v", command, err)
		}
	}
	if staging() != before {
		t.Fatal("staging moved although the promotion was refused")
	}
	os.Remove(filepath.Join(mine, "forgotten.go"))

	// An earlier commit is promoted from a checkout of that commit.
	earlier := run(t, mine, "rev-parse", "HEAD~1")
	if err := memErr(t, mine, "promote", "staging", "--to", earlier); err == nil || !strings.Contains(err.Error(), "git switch --detach "+earlier) {
		t.Fatalf("promoting an earlier commit from the branch tip: %v", err)
	}
	run(t, mine, "switch", "--quiet", "--detach", earlier)
	if out := mem(t, mine, "promote", "staging", "--to", earlier); !strings.Contains(out, "✔ git rev-parse HEAD") || !strings.Contains(out, "✅ PROMOTED") {
		t.Fatalf("promoting the checked-out commit:\n%s", out)
	}
	run(t, mine, "switch", "--quiet", "dev")
	if out := mem(t, mine, "deploy"); !strings.Contains(out, "✔ git rev-parse HEAD") {
		t.Fatalf("deploy from a clean, current checkout:\n%s", out)
	}
}

func TestAMisspeltSettingIsFlaggedBeforeTheChecksAndAtOnboard(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	config := filepath.Join(mine, ".mem", "config.toml")
	data, _ := os.ReadFile(config)
	os.WriteFile(config, append(data, []byte("\n[check]\ncommands = ['false']\n\n[structure]\nignroe = ['dist']\n")...), 0o644)
	run(t, mine, "commit", "--quiet", "-am", "Project checks, misspelt")
	run(t, mine, "push", "--quiet")

	const warning = "⚠️ .mem/config.toml has settings mem does not know: check, structure.ignroe."
	if out := mem(t, mine, "check"); !strings.Contains(out, warning) {
		t.Fatalf("check output:\n%s", out)
	}
	if out := mem(t, mine, "onboard"); !strings.Contains(out, warning) {
		t.Fatalf("onboard output:\n%s", out)
	}
	// With checks set, a promotion's checks still say what else is not read.
	checksConfig(t, mine, `['true']`)
	if out := mem(t, mine, "promote", "staging"); !strings.Contains(out, warning) || !strings.Contains(out, "✔ true") {
		t.Fatalf("promote output:\n%s", out)
	}
}

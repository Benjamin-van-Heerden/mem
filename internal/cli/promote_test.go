package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProductionReleaseWithoutNotesTagsAGeneratedSummary(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "promote", "staging")

	out := mem(t, mine, "promote", "production")
	if !strings.Contains(out, "tagged with a summary of its specs and commits") {
		t.Fatalf("release output:\n%s", out)
	}
	if main, test := run(t, mine, "rev-parse", "origin/main"), run(t, mine, "rev-parse", "origin/test"); main != test {
		t.Fatalf("main %s, test %s", main, test)
	}
	// init created local copies of both stage branches; releases keep them at the remote's.
	if run(t, mine, "rev-parse", "main") != run(t, mine, "rev-parse", "origin/main") || run(t, mine, "rev-parse", "test") != run(t, mine, "rev-parse", "origin/test") || !strings.Contains(out, "The local main branch is at") {
		t.Fatalf("the local stage branches did not follow the release:\n%s", out)
	}
	tag := run(t, mine, "describe", "--tags", "--exact-match", "origin/main")
	if notes := run(t, mine, "for-each-ref", "--format=%(contents)", "refs/tags/"+tag); !strings.HasPrefix(notes, "Release "+tag) || !strings.Contains(notes, "Commits:") {
		t.Fatalf("tag message = %q", notes)
	}
	if _, err := os.Stat(filepath.Join(mine, ".mem", "local", "release-notes.md")); !os.IsNotExist(err) {
		t.Fatalf("a draft was written: %v", err)
	}
}

func TestProductionReleaseDraftsNotesAndReleasesThemOnConfirm(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	releaseConfig(t, mine, "notes = true")
	draft := filepath.Join(mine, ".mem", "local", "release-notes.md")
	mem(t, mine, "promote", "staging")

	if err := memErr(t, mine, "promote", "production", "--confirm"); err == nil || !strings.Contains(err.Error(), "no release notes to confirm") {
		t.Fatalf("confirm without a draft: %v", err)
	}
	mainBefore := run(t, mine, "ls-remote", "origin", "refs/heads/main")
	out := mem(t, mine, "promote", "production")
	if !strings.Contains(out, "Nothing has been pushed yet.") || !strings.Contains(out, "(drafted)") || !strings.Contains(out, "mem promote production --confirm") {
		t.Fatalf("first run output:\n%s", out)
	}
	if after := run(t, mine, "ls-remote", "origin", "refs/heads/main"); after != mainBefore {
		t.Fatalf("drafting moved main: %q -> %q", mainBefore, after)
	}
	data, err := os.ReadFile(draft)
	if err != nil || !strings.HasPrefix(string(data), "<!-- mem:release ") {
		t.Fatalf("draft = %q, %v", data, err)
	}
	edited := strings.SplitN(string(data), "\n", 2)[0] + "\n# Release notes\n\nThe first release, reviewed by the user.\n"
	if err := os.WriteFile(draft, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := mem(t, mine, "promote", "production"); !strings.Contains(out, "(kept: it was written for this release)") {
		t.Fatalf("re-run did not keep the edited draft:\n%s", out)
	}

	mem(t, mine, "promote", "production", "--confirm")
	tag := run(t, mine, "describe", "--tags", "--abbrev=0", "origin/main")
	if notes := run(t, mine, "for-each-ref", "--format=%(contents)", "refs/tags/"+tag); !strings.Contains(notes, "# Release notes\n\nThe first release, reviewed by the user.") || strings.Contains(notes, "<!--") {
		t.Fatalf("tag notes = %q", notes)
	}
	if _, err := os.Stat(draft); !os.IsNotExist(err) {
		t.Fatalf("draft not removed after the release: %v", err)
	}

	commit(t, mine, "feature.txt")
	run(t, mine, "push", "--quiet")
	mem(t, mine, "promote", "staging")
	mem(t, mine, "promote", "production")
	commit(t, mine, "later.txt")
	run(t, mine, "push", "--quiet")
	mem(t, mine, "promote", "staging")
	if err := memErr(t, mine, "promote", "production", "--confirm"); err == nil || !strings.Contains(err.Error(), "drafted for") {
		t.Fatalf("confirm with a stale draft: %v", err)
	}
}

func TestVersionTaggedReleaseUsesItsVersionAsTheOnlyTag(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	releaseConfig(t, mine, "notes = true\nversion_tags = true")
	mem(t, mine, "promote", "staging")

	if err := memErr(t, mine, "promote", "production"); err == nil || !strings.Contains(err.Error(), "--version vX.Y.Z") {
		t.Fatalf("a release without a version: %v", err)
	}
	if err := memErr(t, mine, "promote", "production", "--version", "1.4"); err == nil || !strings.Contains(err.Error(), "not a release version") {
		t.Fatalf("a malformed version: %v", err)
	}
	if err := memErr(t, mine, "deploy"); err == nil || !strings.Contains(err.Error(), "--version vX.Y.Z") {
		t.Fatalf("deploy would make a date tag: %v", err)
	}
	out := mem(t, mine, "promote", "production", "--version", "v1.4.0")
	if !strings.Contains(out, "RELEASE v1.4.0") || !strings.Contains(out, "--version v1.4.0 --confirm") {
		t.Fatalf("draft output:\n%s", out)
	}
	mem(t, mine, "promote", "production", "--version", "v1.4.0", "--confirm")
	tags := run(t, mine, "ls-remote", "--tags", "origin", "v*")
	if !strings.Contains(tags, "refs/tags/v1.4.0") || strings.Count(tags, "refs/tags/") != 2 {
		t.Fatalf("remote tags, expecting v1.4.0 and its peeled commit only:\n%s", tags)
	}
	if body := run(t, mine, "cat-file", "-p", "v1.4.0"); !strings.Contains(body, "# Release v1.4.0") {
		t.Fatalf("the tag lost the notes:\n%s", body)
	}
}

// releaseConfig adds a [release] section to the project's config and publishes it.
func releaseConfig(t *testing.T, root, settings string) {
	t.Helper()
	config := filepath.Join(root, ".mem", "config.toml")
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, append(data, []byte("\n[release]\n"+settings+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, root, "commit", "--quiet", "-am", "Release settings")
	run(t, root, "push", "--quiet")
}

// memErr runs mem and returns its error, for commands expected to fail.
func memErr(t *testing.T, root string, args ...string) error {
	t.Helper()
	cmd := New()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs(append(args, "--dir", root))
	return cmd.Execute()
}

func TestProductionReleaseRefusesWhatWasNotReviewedOrIsNotOnDevelopment(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	releaseConfig(t, mine, "notes = true")
	draft := filepath.Join(mine, ".mem", "local", "release-notes.md")
	mem(t, mine, "promote", "staging")
	mem(t, mine, "promote", "production")

	// An agent rewrote the notes without the line that records the commit they were written for.
	if err := os.WriteFile(draft, []byte("# Release notes\r\n\r\nReviewed.\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := memErr(t, mine, "promote", "production", "--confirm"); err == nil || !strings.Contains(err.Error(), "has lost its first line") {
		t.Fatalf("confirming notes without their marker: %v", err)
	}
	// Saved with Windows line endings, the marker still counts and the tag holds no carriage returns.
	mem(t, mine, "promote", "production")
	data, _ := os.ReadFile(draft)
	if err := os.WriteFile(draft, []byte(strings.ReplaceAll(string(data), "\n", "\r\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := mem(t, mine, "promote", "production", "--confirm"); !strings.Contains(out, "✅ PROMOTED") {
		t.Fatalf("confirm output:\n%s", out)
	}
	tag := run(t, mine, "describe", "--tags", "--exact-match", "origin/main")
	if notes := run(t, mine, "for-each-ref", "--format=%(contents)", "refs/tags/"+tag); strings.Contains(notes, "\r") {
		t.Fatalf("tag message has carriage returns: %q", notes)
	}

	// A hotfix committed straight to production is divergence, not "already current".
	run(t, mine, "switch", "--quiet", "--detach", "origin/main")
	commit(t, mine, "hotfix.go")
	run(t, mine, "push", "--quiet", "--no-verify", "origin", "HEAD:main")
	run(t, mine, "switch", "--quiet", "dev")
	if err := memErr(t, mine, "promote", "production"); err == nil || !strings.Contains(err.Error(), "origin/main has 1 commit(s) that are not on test") {
		t.Fatalf("promoting over a hotfix on production: %v", err)
	}
}

func TestProductionReleaseRefusesStagingCommitsThatDevelopmentLacks(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "promote", "staging")
	run(t, mine, "switch", "--quiet", "--detach", "origin/test")
	commit(t, mine, "straight_to_staging.go")
	run(t, mine, "push", "--quiet", "--no-verify", "origin", "HEAD:test")
	run(t, mine, "switch", "--quiet", "dev")
	err := memErr(t, mine, "promote", "production")
	if err == nil || !strings.Contains(err.Error(), "origin/test has 1 commit(s) that are not on dev, so they cannot be released") {
		t.Fatalf("releasing a commit development lacks: %v", err)
	}
	if main := run(t, mine, "ls-remote", "origin", "refs/heads/main"); strings.Contains(main, run(t, mine, "rev-parse", "origin/test")) {
		t.Fatalf("production moved: %s", main)
	}
}

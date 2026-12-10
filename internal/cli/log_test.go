package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/work"
)

// sharedProject returns a mem project on dev and a teammate's clone of it, sharing a bare remote.
func sharedProject(t *testing.T) (mine, teammate string) {
	t.Helper()
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	run(t, base, "init", "--quiet", "--bare", "-b", "main", remote)
	mine = filepath.Join(base, "mine")
	run(t, base, "clone", "--quiet", remote, mine)
	run(t, mine, "config", "user.name", "Test User")
	run(t, mine, "config", "user.email", "test@example.com")
	commit(t, mine, "README.md")
	run(t, mine, "push", "--quiet", "origin", "HEAD:main")
	mem(t, mine, "init", "--protect=false", "--no-template")
	teammate = filepath.Join(base, "teammate")
	run(t, base, "clone", "--quiet", "-b", "dev", remote, teammate)
	return mine, teammate
}

// fillLog writes a finished log body in place of the template.
func fillLog(t *testing.T, root string) string {
	t.Helper()
	logs, _ := filepath.Glob(filepath.Join(root, ".mem/logs/*.md"))
	if len(logs) != 1 {
		t.Fatalf("logs = %v", logs)
	}
	data, _ := os.ReadFile(logs[0])
	front := strings.SplitN(string(data), "---\n", 3)
	body := "# Work Log - Tidy the parser\n\n## What Was Accomplished\n\nSplit the parser.\n"
	if err := os.WriteFile(logs[0], []byte("---\n"+front[1]+"---\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
	return logs[0]
}

func TestLogCommitRefusesAnUnfilledLog(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "log", "new")
	cmd := New()
	cmd.SetOut(new(strings.Builder))
	cmd.SetArgs([]string{"log", "commit", "--dir", mine})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "unfilled placeholder") {
		t.Fatalf("an unfilled log was committed: %v", err)
	}
}

func TestLogCommitRefusesALogThatGitIgnores(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	writeFile(t, mine, ".gitignore", "logs/\n")
	run(t, mine, "add", ".gitignore")
	run(t, mine, "commit", "--quiet", "-m", "Ignore logs")
	mem(t, mine, "log", "new")
	fillLog(t, mine)
	cmd := New()
	cmd.SetOut(new(strings.Builder))
	cmd.SetArgs([]string{"log", "commit", "--dir", mine})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "is ignored by Git (.gitignore:1:logs/)") {
		t.Fatalf("an ignored log was reported as committed: %v", err)
	}
}

func TestLogCommitCommitsRecordsSyncsAndPushes(t *testing.T) {
	t.Parallel()
	mine, teammate := sharedProject(t)
	commit(t, teammate, "theirs.txt")
	run(t, teammate, "push", "--quiet")

	commit(t, mine, "parser.go")
	mem(t, mine, "todo", "new", "Benchmark the parser", "Compare with the old one.")
	mem(t, mine, "log", "new")
	fillLog(t, mine)
	writeFile(t, mine, "scratch.go", "package scratch\n")
	writeFile(t, mine, ".mem/specs/other_session/spec.md", "---\ntitle: Another session's draft\nstatus: draft\n---\n")

	out := mem(t, mine, "log", "commit", ".mem/todos/benchmark_parser.md")
	if !strings.Contains(out, "Committed the log and the records you named: Work log: Tidy the parser") || !strings.Contains(out, "Rebased") || !strings.Contains(out, "Pushed") {
		t.Fatalf("log commit output:\n%s", out)
	}
	if local, remote := run(t, mine, "rev-parse", "HEAD"), run(t, mine, "rev-parse", "origin/dev"); local != remote {
		t.Fatalf("dev %s does not match origin/dev %s", local, remote)
	}
	if _, err := os.Stat(filepath.Join(mine, "theirs.txt")); err != nil {
		t.Fatal("the teammate's commit was not brought in")
	}
	if status := run(t, mine, "status", "--porcelain", "--untracked-files=all"); status != "?? .mem/specs/other_session/spec.md\n?? scratch.go" {
		t.Fatalf("status after log commit = %q, want only the other session's record and scratch.go", status)
	}
	if !strings.Contains(out, "⚠️ 1 file(s) outside .mem/ have uncommitted changes") || strings.Contains(out, "log is committed and pushed") {
		t.Fatalf("uncommitted code was not reported:\n%s", out)
	}
	if !strings.Contains(out, "Records left uncommitted (not in the paths you named):\n  .mem/specs/other_session/spec.md") || !strings.Contains(out, "⚠️ Changed .mem/ records outside the paths you named") {
		t.Fatalf("the record left uncommitted was not listed:\n%s", out)
	}

	os.Remove(filepath.Join(mine, "scratch.go"))
	os.RemoveAll(filepath.Join(mine, ".mem/specs/other_session"))
	if err := memErr(t, mine, "log", "commit", "parser.go"); err == nil || !strings.Contains(err.Error(), "parser.go is not a .mem/ record") {
		t.Fatalf("log commit accepted a code path: %v", err)
	}
	if out := mem(t, mine, "log", "commit"); !strings.Contains(out, "already committed") || !strings.Contains(out, "the log is committed and pushed: dev matches origin/dev") || strings.Contains(out, "session is closed") {
		t.Fatalf("a clean log commit was not confirmed:\n%s", out)
	}
}

func TestLogNewListsTheFilesAndCommitsSinceTheLastLog(t *testing.T) {
	t.Parallel()
	mine, teammate := sharedProject(t)
	commit(t, mine, "lexer.go")
	commit(t, mine, "parser.go")
	writeFile(t, teammate, "theirs.go", "package theirs\n")
	run(t, teammate, "add", "theirs.go")
	run(t, teammate, "-c", "user.email=ana@example.com", "commit", "--quiet", "-m", "Their work")
	run(t, teammate, "push", "--quiet")
	mem(t, mine, "sync")
	writeFile(t, mine, "docs/parser.md", "one\ntwo\nthree\n")
	hashes := strings.Split(run(t, mine, "log", "--format=%h", "-n", "3", "--author=test@example.com"), "\n")

	mem(t, mine, "log", "new")
	logs, _ := filepath.Glob(filepath.Join(mine, ".mem/logs/*.md"))
	data, _ := os.ReadFile(logs[0])
	log := string(data)
	var meta work.LogMeta
	if _, err := work.ReadMarkdown(logs[0], &meta); err != nil || strings.Join(meta.Commits, " ") != hashes[1]+" "+hashes[0] {
		t.Fatalf("the log does not record the user's two work commits, oldest first:\n%s", log)
	}
	if !strings.Contains(log, "## Key Files Affected\n\n- `docs/parser.md` (3 lines)\n- `lexer.go` (1 lines)\n- `parser.go` (1 lines)\n\n{\nSay what changed") || strings.Contains(log, "theirs.go") {
		t.Fatalf("key files are not listed from Git:\n%s", log)
	}
	if !strings.Contains(log, "## Goal\n") || !strings.Contains(log, "## Notes\n") || strings.Contains(log, "Overarching") || strings.Contains(log, "Errors and Barriers") {
		t.Fatalf("the log does not use the checkpoint template:\n%s", log)
	}
}

func writeLog(t *testing.T, root, name, user string, created time.Time, title string) {
	t.Helper()
	writeFile(t, root, ".mem/logs/"+name+".md", fmt.Sprintf("---\ncreated_at: %q\nuser: %s\n---\n# Work Log - %s\n\nBody of %s.\n", created.Format(time.RFC3339), user, title, title))
}

func TestOnboardShowsTheUsersRecentLogsInFullAndListsOthers(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	now := time.Now()
	writeLog(t, mine, "test_user_older", "test_user", now.AddDate(0, 0, -20), "Older work")
	writeLog(t, mine, "test_user_old", "test_user", now.AddDate(0, 0, -5), "Earlier work")
	writeLog(t, mine, "test_user_new", "test_user", now.AddDate(0, 0, -1), "Latest work")
	writeLog(t, mine, "ana_recent", "ana", now.AddDate(0, 0, -3), "Ana's recent work")
	writeLog(t, mine, "ana_old", "ana", now.AddDate(0, 0, -30), "Ana's old work")
	writeFile(t, mine, ".mem/todos/benchmark.md", fmt.Sprintf("---\ntitle: Benchmark the parser\nstatus: open\ncreated_at: %q\n---\n\nCompare.\n", now.AddDate(0, 0, -12).Format(time.RFC3339)))

	out := mem(t, mine, "onboard", "--offline")
	latest, earlier := strings.Index(out, "Your latest log.\nDate: "), strings.Index(out, "An earlier log of yours.")
	if latest < 0 || earlier < latest || !strings.Contains(out, "Body of Latest work.") || !strings.Contains(out, "Body of Earlier work.") || strings.Contains(out, "Body of Older work.") || strings.Contains(out, "Body of Ana's recent work.") {
		t.Fatalf("the user's recent logs should be shown in full, newest first, and no others:\n%s", out)
	}
	if !strings.Contains(out, "Ana's recent work") || strings.Contains(out, "Ana's old work") || strings.Contains(out, "Older work") {
		t.Fatalf("recent logs are not listed as expected:\n%s", out)
	}
	if !strings.Contains(out, "12 days") {
		t.Fatalf("todo age missing:\n%s", out)
	}
	if strings.Contains(out, "what the recent work logs say comes next") || !strings.Contains(out, "Work logs are background") {
		t.Fatalf("the onboard instruction still takes open work from logs:\n%s", out)
	}
}

func TestOnboardRemovesTodoClaimsFromOlderProjects(t *testing.T) {
	t.Parallel()
	mine, teammate := sharedProject(t)
	config := filepath.Join(mine, ".mem", "config.toml")
	data, _ := os.ReadFile(config)
	os.WriteFile(config, []byte(strings.Replace(string(data), "schema = 5", "schema = 1", 1)), 0o644)
	writeFile(t, mine, ".mem/todos/benchmark.md", "---\ntitle: Benchmark the parser\nstatus: claimed\ncreated_at: \"2026-09-01T10:00:00+02:00\"\nclaimed_by: ana\nclaimed_at: \"2026-09-02T10:00:00+02:00\"\n---\n\nCompare.\n")
	run(t, mine, "add", "--all")
	run(t, mine, "commit", "--quiet", "-m", "A project from before schema 2")
	run(t, mine, "push", "--quiet")

	if out := mem(t, mine, "onboard", "--offline"); !strings.Contains(out, "Upgraded the project format to schema 5.") {
		t.Fatalf("onboard did not upgrade:\n%s", out)
	}
	todo, _ := os.ReadFile(filepath.Join(mine, ".mem", "todos", "benchmark.md"))
	if string(todo) != "---\ntitle: Benchmark the parser\ncreated_at: \"2026-09-01T10:00:00+02:00\"\n---\n\nCompare.\n" {
		t.Fatalf("todo after the upgrade:\n%s", todo)
	}
	mem(t, mine, "sync")
	run(t, teammate, "pull", "--quiet")
	if shared, _ := os.ReadFile(filepath.Join(teammate, ".mem", "todos", "benchmark.md")); strings.Contains(string(shared), "claimed") {
		t.Fatalf("the upgraded todo was not committed and shared:\n%s", shared)
	}
}

func TestRecentLogsStopsShowingLogsInFullAtTheSizeCap(t *testing.T) {
	t.Parallel()
	now := time.Now()
	logAt := func(name string, daysAgo int, size int) work.Log {
		return work.Log{Name: name, Body: strings.Repeat("x", size), Meta: work.LogMeta{User: "me", Created: now.AddDate(0, 0, -daysAgo).Format(time.RFC3339)}}
	}
	full, others := recentLogs([]work.Log{logAt("a", 0, 7000), logAt("b", 1, 7000), logAt("c", 2, 100)}, "me", now)
	if len(full) != 1 || full[0].Name != "a" || len(others) != 2 {
		t.Fatalf("full = %v, others = %v", full, others)
	}
	if full, _ := recentLogs([]work.Log{logAt("a", 0, 20000)}, "me", now); len(full) != 1 {
		t.Fatal("the latest log is not shown when it alone exceeds the cap")
	}
}

func TestLogNewRaisesTheQueueBeforeTheLogIsWritten(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	specs := filepath.Join(mine, ".mem", "specs")
	mem(t, mine, "spec", "new", "Parser")
	mem(t, mine, "task", "new", "Tokenize", "Split input into tokens.", "--spec", "parser")
	setField(t, filepath.Join(specs, "parser", "spec.md"), "status", "active\nassigned_to: alice")
	run(t, mine, "add", "--all")
	oldCommit(t, mine, 20, "Old spec")
	mem(t, mine, "spec", "new", "Search")
	mem(t, mine, "task", "new", "Index", "Build the index.", "--spec", "search")
	setField(t, filepath.Join(specs, "search", "tasks", "01_index.md"), "status", "completed")
	mem(t, mine, "todo", "new", "Flaky CI", "The cache step fails sometimes.")
	backdate(t, mine, "flaky_ci", 20)

	out := mem(t, mine, "log", "new")
	for _, want := range []string{
		"🧹 QUEUE",
		"- Search (search), tasks 1/1",
		"- Parser (parser, alice), tasks 0/1, unchanged for 20 days; next task: Tokenize (tokenize)",
		"- Flaky CI (flaky_ci, medium), last reviewed 20 days ago",
		"1. Complete the finished specs under 🧹 QUEUE now",
		"the work log you are writing is the one `mem spec complete` asks for, so do not start another.",
		"2. Put each stalled spec under 🧹 QUEUE to the user",
		"3. Review the todos due for review under 🧹 QUEUE",
		"4. Read .mem/logs/",
		"the todos you added, deleted or re-confirmed",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("log new lacks %q:\n%s", want, out)
		}
	}
}

func TestFolderLogNewRaisesTodosDueForReview(t *testing.T) {
	blockGit(t)
	root := t.TempDir()
	mem(t, root, "init", "--folder", "--name", "work", "--description", "Our documents")
	mem(t, root, "todo", "new", "Archive receipts", "Scan them.")
	backdate(t, root, "archive_receipts", 20)
	out := mem(t, root, "log", "new")
	if !strings.Contains(out, "- Archive receipts (archive_receipts, medium), last reviewed 20 days ago") || !strings.Contains(out, "1. Review the todos due for review under 🧹 QUEUE") {
		t.Fatalf("folder log new does not raise the todo:\n%s", out)
	}
	if strings.Contains(out, "Commit the changed todo files") {
		t.Fatalf("folder log new talks about commits:\n%s", out)
	}
}

func TestLogCommitTakesTheNamedLogAndSkipsRecordsWithNothingToCommit(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	if out := mem(t, mine, "log", "new"); !strings.Contains(out, "Run `mem log commit test_user_") {
		t.Fatalf("log new does not name its log in the commit command:\n%s", out)
	}
	logs, _ := filepath.Glob(filepath.Join(mine, ".mem/logs/*.md"))
	template, _ := os.ReadFile(logs[0])
	first := fillLog(t, mine)
	// Another session of the same user starts a log of its own and has not filled it in.
	later := time.Now().Add(time.Minute)
	other := "test_user_" + later.Format("20060102_150405")
	writeFile(t, mine, ".mem/logs/"+other+".md", fmt.Sprintf("---\ncreated_at: %q\nuser: test_user\n---\n%s", later.Format(time.RFC3339), strings.SplitN(string(template), "---\n", 3)[2]))

	if err := memErr(t, mine, "log", "commit"); err == nil || !strings.Contains(err.Error(), "unfilled placeholder") {
		t.Fatalf("log commit without a name takes the newest log, which is unfilled: %v", err)
	}
	rel, _ := filepath.Rel(mine, first)
	if err := memErr(t, mine, "log", "commit", filepath.ToSlash(rel), ".mem/logs/"+other+".md"); err == nil || !strings.Contains(err.Error(), "never filled in") {
		t.Fatalf("an unfilled log must not be committed as a record: %v", err)
	}
	out := mem(t, mine, "log", "commit", filepath.ToSlash(rel), ".mem/todos/already_deleted.md")
	for _, want := range []string{"📝 WORK LOG COMMITTED: Tidy the parser", "Committed the log and the records you named", "Nothing to commit for .mem/todos/already_deleted.md"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log commit output lacks %q:\n%s", want, out)
		}
	}
	if files := run(t, mine, "show", "--name-only", "--format=", "HEAD"); strings.TrimSpace(files) != filepath.ToSlash(rel) {
		t.Fatalf("the log commit holds:\n%s", files)
	}
}

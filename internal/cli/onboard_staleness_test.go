package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
)

// oldCommit commits everything staged with author and committer dates daysAgo in the past.
func oldCommit(t *testing.T, dir string, daysAgo int, message string) {
	t.Helper()
	date := time.Now().AddDate(0, 0, -daysAgo).Format(time.RFC3339)
	env := []string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date}
	if _, err := git.RunEnv(context.Background(), dir, env, "commit", "--quiet", "-m", message); err != nil {
		t.Fatal(err)
	}
}

// setField rewrites one frontmatter line of a record, such as its status.
func setField(t *testing.T, path, field, value string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, field+":") {
			lines[i] = field + ": " + value
		}
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}

func onboardContext(t *testing.T, root string) string {
	t.Helper()
	out := mem(t, root, "onboard", "--offline")
	if data, err := os.ReadFile(filepath.Join(root, ".mem", "local", "onboard.md")); err == nil {
		out += string(data)
	}
	return out
}

func TestOnboardRaisesTheQueueAndForgottenBranches(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	specs := filepath.Join(mine, ".mem", "specs")

	// An active spec and a draft, both untouched for 20 days.
	mem(t, mine, "spec", "new", "Parser")
	mem(t, mine, "task", "new", "Tokenize", "Split input into tokens.", "--spec", "parser")
	setField(t, filepath.Join(specs, "parser", "spec.md"), "status", "active\nassigned_to: test_user")
	mem(t, mine, "spec", "new", "Billing")
	run(t, mine, "add", "--all")
	oldCommit(t, mine, 20, "Old specs")

	// Two specs whose tasks are all closed: one unassigned, one assigned to a teammate.
	mem(t, mine, "spec", "new", "Search")
	mem(t, mine, "task", "new", "Index", "Build the index.", "--spec", "search")
	setField(t, filepath.Join(specs, "search", "tasks", "01_index.md"), "status", "completed")
	mem(t, mine, "spec", "new", "Export")
	mem(t, mine, "task", "new", "CSV", "Write CSV.", "--spec", "export")
	setField(t, filepath.Join(specs, "export", "spec.md"), "status", "active\nassigned_to: alice")
	setField(t, filepath.Join(specs, "export", "tasks", "01_csv.md"), "status", "dropped")

	// Seven todos nobody has looked at for three weeks or more, and one fresh one.
	for i := 1; i <= 7; i++ {
		slug := fmt.Sprintf("chore_%d", i)
		mem(t, mine, "todo", "new", fmt.Sprintf("Chore %d", i))
		backdate(t, mine, slug, 20+i)
	}
	mem(t, mine, "todo", "new", "Fresh")
	run(t, mine, "add", "--all")
	run(t, mine, "commit", "--quiet", "-m", "Recent records")
	run(t, mine, "push", "--quiet")

	// A branch nobody has touched for 30 days.
	run(t, mine, "switch", "--quiet", "-c", "spike")
	os.WriteFile(filepath.Join(mine, "unused.txt"), []byte("old\n"), 0o644)
	run(t, mine, "add", "unused.txt")
	oldCommit(t, mine, 30, "Old spike")
	run(t, mine, "push", "--quiet", "-u", "origin", "spike")
	run(t, mine, "switch", "--quiet", "dev")

	out := onboardContext(t, mine)
	for _, want := range []string{
		"🧹 QUEUE",
		"Finished specs: every task is closed, but the spec is still open.\n- Search (search), tasks 1/1",
		"Finished specs assigned to others:\n- Export (export), tasks 1/1, 1 dropped, assigned to alice",
		"- Parser (parser, test_user), tasks 0/1, unchanged for 20 days; next task: Tokenize (tokenize)",
		"Drafts not started: no change for over 14 days.\n- Billing (billing), unchanged for 20 days",
		"Todos due for review: 7 not reviewed for over 14 days; these are the 5 waiting longest, and the other 2 come up at later checkpoints.",
		"- Chore 7 (chore_7, medium), last reviewed 27 days ago",
		"- Chore 3 (chore_3, medium), last reviewed 23 days ago",
		"⏳ CHECK THESE",
		"Branch origin/spike is not merged into dev and has had no commit for 30 days (last by Test User)",
		"Complete the finished specs under 🧹 QUEUE now, without asking first: for each of Search (search)",
		"Do this even when the user has already named other work: it is bookkeeping.",
		"Tell the user that Export (export) look finished",
		"Put each stalled spec under 🧹 QUEUE to the user with its next task",
		"`mem task drop <task> \"<reason>\" --spec <spec>`",
		"Ask the user about each draft under 🧹 QUEUE",
		"Review the todos due for review under 🧹 QUEUE",
		"Do the review before taking up new work, unless the user decides otherwise.",
		"Go through each branch under ⏳ CHECK THESE with the user",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("onboard lacks %q:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"Chore 2 (chore_2", "Fresh (fresh", "Active spec parser"} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("onboard shows %q:\n%s", unwanted, out)
		}
	}
	if i, j := strings.Index(out, "Complete the finished specs"), strings.Index(out, "Summarize the project state"); i > j {
		t.Fatalf("the queue steps do not come before the summary:\n%s", out)
	}
}

func TestFolderOnboardRaisesTodosDueForReviewOnly(t *testing.T) {
	blockGit(t)
	root := t.TempDir()
	mem(t, root, "init", "--folder", "--name", "work", "--description", "Our documents")
	mem(t, root, "todo", "new", "Archive receipts", "Scan them.", "--priority", "low")
	backdate(t, root, "archive_receipts", 30)
	out := onboardContext(t, root)
	for _, want := range []string{"🧹 QUEUE", "- Archive receipts (archive_receipts, medium (raised from low)), last reviewed 30 days ago", "Review the todos due for review under 🧹 QUEUE"} {
		if !strings.Contains(out, want) {
			t.Fatalf("folder onboard lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Commit the changed todo files") || strings.Contains(out, "mem spec") || strings.Contains(out, "Finished specs") {
		t.Fatalf("folder onboard talks about commits or specs:\n%s", out)
	}
}

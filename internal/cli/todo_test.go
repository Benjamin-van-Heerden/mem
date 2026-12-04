package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTodoListShowsEveryOpenTodoWithItsAge(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "todo", "new", "Parser docs", "Document the grammar.")
	mem(t, mine, "todo", "new", "Flaky CI", "The cache step fails sometimes.")

	out := mem(t, mine, "todo", "list")
	if !strings.Contains(out, "flaky_ci") || !strings.Contains(out, "parser_docs") || !strings.Contains(out, "today") {
		t.Fatalf("todo list:\n%s", out)
	}
}

func TestTodoPrioritiesOrderTheTodosAndCriticalOnesLeadOnboard(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "todo", "new", "Parser docs", "Document the grammar.", "--priority", "low")
	mem(t, mine, "todo", "new", "Flaky CI", "The cache step fails sometimes.")
	mem(t, mine, "todo", "new", "Refunds broken", "Refunds fail for every order.", "--priority", "high")
	if err := memErr(t, mine, "todo", "new", "Typo", "", "--priority", "urgent"); err == nil || !strings.Contains(err.Error(), `unknown priority "urgent"`) {
		t.Fatalf("an unknown priority was accepted: %v", err)
	}

	order := func(out string, slugs ...string) bool {
		last := -1
		for _, s := range slugs {
			i := strings.Index(out, s)
			if i <= last {
				return false
			}
			last = i
		}
		return true
	}
	if out := mem(t, mine, "todo", "list"); !order(out, "refunds_broken", "flaky_ci", "parser_docs") || !strings.Contains(out, "medium") {
		t.Fatalf("todos are not ordered by priority:\n%s", out)
	}
	if out := mem(t, mine, "onboard", "--offline"); strings.Contains(out, "Critical todos are open") {
		t.Fatalf("onboard named critical todos when there are none:\n%s", out)
	}

	if out := mem(t, mine, "todo", "priority", "refunds_broken", "critical"); !strings.Contains(out, "high → critical") {
		t.Fatalf("todo priority:\n%s", out)
	}
	if out := mem(t, mine, "todo", "show", "refunds_broken"); !strings.Contains(out, "Priority: critical") {
		t.Fatalf("todo show:\n%s", out)
	}
	if out := mem(t, mine, "onboard", "--offline"); !strings.Contains(out, "Critical todos are open: Refunds broken (refunds_broken).") {
		t.Fatalf("onboard does not lead with the critical todo:\n%s", out)
	}
}

// backdate moves a todo's creation time daysAgo into the past, as if nobody had looked at it since.
func backdate(t *testing.T, root, slug string, daysAgo int) {
	t.Helper()
	path := filepath.Join(root, ".mem", "todos", slug+".md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().AddDate(0, 0, -daysAgo).Format(time.RFC3339)
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "created_at:") {
			lines[i] = "created_at: \"" + stamp + "\""
		}
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnUnreviewedTodoClimbsUntilItsPriorityIsConfirmed(t *testing.T) {
	root := folderProject(t)
	mem(t, root, "todo", "new", "Archive receipts", "Scan the 2025 receipts.", "--priority", "low")
	backdate(t, root, "archive_receipts", 45)

	for _, cmd := range [][]string{{"todo", "list"}, {"todo", "show", "archive_receipts"}} {
		if out := mem(t, root, cmd...); !strings.Contains(out, "high (raised from low)") {
			t.Fatalf("%v does not show the raised priority:\n%s", cmd, out)
		}
	}
	if out := mem(t, root, "todo", "show", "archive_receipts"); !strings.Contains(out, "Last reviewed: 45 days ago") {
		t.Fatalf("todo show lacks the review age:\n%s", out)
	}

	out := mem(t, root, "todo", "priority", "archive_receipts", "low")
	if !strings.Contains(out, "high (raised from low) → low. Marked reviewed: it is due for review again in 14 days.") {
		t.Fatalf("todo priority:\n%s", out)
	}
	if out := mem(t, root, "todo", "show", "archive_receipts"); !strings.Contains(out, "Priority: low\n") || !strings.Contains(out, "Last reviewed: today") {
		t.Fatalf("confirming the priority did not reset the review:\n%s", out)
	}
}

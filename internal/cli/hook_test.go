package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
)

func TestPostCommitHookNudgesAfterWorkCommitsAndStaysQuietForMem(t *testing.T) {
	mine, _ := sharedProject(t)
	for _, file := range []string{"a.go", "b.go", "c.go"} {
		commit(t, mine, file)
	}

	out := mem(t, mine, "hook", "post-commit")
	if !strings.Contains(out, "mem: 3 commits, 3 files and 3 lines of work since your last work log or completed task.") || !strings.Contains(out, "mem: 3 commits on dev are not pushed") {
		t.Fatalf("post-commit output:\n%s", out)
	}

	t.Setenv(git.InternalEnv, "1")
	if out := mem(t, mine, "hook", "post-commit"); out != "" {
		t.Fatalf("post-commit spoke during one of mem's own Git commands:\n%s", out)
	}
}

func TestPromptHookStaysQuietUntilAWorkLogIsCalledFor(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	commit(t, mine, "a.go")
	if out := mem(t, mine, "hook", "prompt"); out != "" {
		t.Fatalf("prompt hook spoke below the thresholds:\n%s", out)
	}
	writeFile(t, mine, "parser.go", strings.Repeat("x\n", 1200))
	out := mem(t, mine, "hook", "prompt")
	if !strings.HasPrefix(out, "mem: 1 commit, 2 files and 1201 lines of work since your last work log or completed task. A work log is due") || !strings.Contains(out, "if you are in the middle of a change, finish it first") {
		t.Fatalf("prompt hook output:\n%s", out)
	}
	if out := mem(t, t.TempDir(), "hook", "prompt"); out != "" {
		t.Fatalf("prompt hook spoke outside a mem project:\n%s", out)
	}
}

// memWithInput runs mem with stdin, as an agent's hook does.
func memWithInput(t *testing.T, root, stdin string, args ...string) string {
	t.Helper()
	cmd := New()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetArgs(append(args, "--dir", root))
	if err := cmd.Execute(); err != nil {
		t.Fatalf("mem %s: %v\n%s", strings.Join(args, " "), err, out.String())
	}
	return out.String()
}

func TestStopHookAsksForADueWorkLogOncePerStateOfWork(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	const completed = `{"status": "completed", "loop_count": 0}`
	followUp := func(stdin string) string {
		t.Helper()
		out := memWithInput(t, mine, stdin, "hook", "stop")
		var reply map[string]string
		if err := json.Unmarshal([]byte(out), &reply); err != nil {
			t.Fatalf("stop hook output is not a JSON object: %q", out)
		}
		return reply["followup_message"]
	}

	commit(t, mine, "a.go")
	if msg := followUp(completed); msg != "" {
		t.Fatalf("follow-up below the due level: %q", msg)
	}
	writeFile(t, mine, "parser.go", strings.Repeat("x\n", 1200))
	for _, stdin := range []string{`{"status": "aborted", "loop_count": 0}`, `{"status": "error", "loop_count": 0}`, `{"status": "completed", "loop_count": 1}`, "not json"} {
		if msg := followUp(stdin); msg != "" {
			t.Fatalf("follow-up for %s: %q", stdin, msg)
		}
	}
	msg := followUp(completed)
	if !strings.HasPrefix(msg, "mem: This is an automatic follow-up from mem, not a message from the user. 1 commit, 2 files and 1201 lines of work") || !strings.Contains(msg, "`mem log new`, then `mem log commit`") {
		t.Fatalf("follow-up with a log due: %q", msg)
	}
	if msg := followUp(completed); msg != "" {
		t.Fatalf("asked again with no new work: %q", msg)
	}
	writeFile(t, mine, "lexer.go", "x\n")
	if msg := followUp(completed); !strings.Contains(msg, "3 files and 1202 lines") {
		t.Fatalf("not asked again after more work: %q", msg)
	}
	if msg := memWithInput(t, t.TempDir(), completed, "hook", "stop"); msg != "{}\n" {
		t.Fatalf("stop hook outside a mem project: %q", msg)
	}
}

func TestClaudeHooksStayQuietWhenCursorRunsThem(t *testing.T) {
	mine, _ := sharedProject(t)
	commit(t, mine, "a.go")
	writeFile(t, mine, "parser.go", strings.Repeat("x\n", 1200))
	if out := mem(t, mine, "hook", "prompt"); out == "" {
		t.Fatal("the prompt hook has nothing to say, so the test proves nothing")
	}

	t.Setenv("CURSOR_VERSION", "3.24.9")
	if out := mem(t, mine, "hook", "prompt"); out != "" {
		t.Fatalf("prompt hook spoke under Cursor:\n%s", out)
	}
	if out := mem(t, mine, "hook", "compact"); out != "" {
		t.Fatalf("compaction hook spoke under Cursor:\n%s", out)
	}
}

// finishSpec records a spec whose one task is completed.
func finishSpec(t *testing.T, root, title, slug string) {
	t.Helper()
	mem(t, root, "spec", "new", title)
	mem(t, root, "task", "new", "Build", "Build it.", "--spec", slug)
	setField(t, filepath.Join(root, ".mem", "specs", slug, "tasks", "01_build.md"), "status", "completed")
}

func TestPromptHookRemindsOfFinishedSpecsOncePerChange(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	finishSpec(t, mine, "Search", "search")
	if out := mem(t, mine, "hook", "prompt"); out != "mem: Spec Search (search) has all its tasks closed but is still open: check its Success Criteria against the code and run `mem spec complete search` at the next natural stopping point.\n" {
		t.Fatalf("prompt hook output:\n%s", out)
	}
	if out := mem(t, mine, "hook", "prompt"); out != "" {
		t.Fatalf("prompt hook repeated the reminder at once:\n%s", out)
	}

	finishSpec(t, mine, "Export", "export")
	if out := mem(t, mine, "hook", "prompt"); !strings.Contains(out, "Export (export)") || !strings.Contains(out, "Search (search)") || !strings.Contains(out, "have all their tasks closed") {
		t.Fatalf("prompt hook did not remind of a newly finished spec:\n%s", out)
	}

	marker := filepath.Join(mine, ".mem", "local", "queue_nudge")
	dayAgo := time.Now().Add(-25 * time.Hour)
	os.Chtimes(marker, dayAgo, dayAgo)
	if out := mem(t, mine, "hook", "prompt"); !strings.Contains(out, "have all their tasks closed") {
		t.Fatalf("prompt hook did not repeat the reminder after a day:\n%s", out)
	}

	mem(t, mine, "spec", "abandon", "search", "--reason", "test")
	mem(t, mine, "spec", "abandon", "export", "--reason", "test")
	if out := mem(t, mine, "hook", "prompt"); out != "" {
		t.Fatalf("prompt hook spoke with nothing finished:\n%s", out)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the reminder record outlived the finished specs")
	}
}

func TestStartingSpecWorkNamesYourFinishedSpecs(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	finishSpec(t, mine, "Search", "search")
	mem(t, mine, "spec", "new", "Export")
	mem(t, mine, "task", "new", "CSV", "Write CSV.", "--spec", "export")
	out := mem(t, mine, "spec", "start", "export")
	for _, want := range []string{"🧹 YOUR OTHER SPECS", "- Search (search) has all its tasks closed but is still open: once its Success Criteria hold, run `mem spec complete search`.", "Settle your other specs under 🧹 YOUR OTHER SPECS"} {
		if !strings.Contains(out, want) {
			t.Fatalf("spec start lacks %q:\n%s", want, out)
		}
	}
	if out := mem(t, mine, "spec", "new", "Import"); !strings.Contains(out, "- Search (search) has all its tasks closed") || strings.Contains(out, "Export (export)") {
		t.Fatalf("spec new does not name exactly the finished spec:\n%s", out)
	}
}

func TestTheWorkLogNudgeClearsAfterALogDespiteFilesLeftUncommitted(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	// Another session's unfinished work sits in the checkout.
	writeFile(t, mine, "parser.go", strings.Repeat("x\n", 1300))
	if out := mem(t, mine, "hook", "prompt"); !strings.Contains(out, "A work log is due") {
		t.Fatalf("prompt hook before the log:\n%s", out)
	}
	mem(t, mine, "log", "new")
	fillLog(t, mine)
	mem(t, mine, "log", "commit")
	if out := mem(t, mine, "hook", "prompt"); out != "" {
		t.Fatalf("the nudge did not clear after the log:\n%s", out)
	}
	writeFile(t, mine, "lexer.go", strings.Repeat("x\n", 1300))
	if out := mem(t, mine, "hook", "prompt"); !strings.Contains(out, "1 file and 1300 lines of work") {
		t.Fatalf("prompt hook after new work:\n%s", out)
	}
}

func TestAnUnreadableTodoIsNamedAndTheOthersStillList(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "todo", "new", "Fix footer", "The footer overlaps.")
	writeFile(t, mine, ".mem/todos/notes.md", "Just some notes.\n")
	for _, command := range []string{"onboard", "todo list"} {
		out := mem(t, mine, strings.Fields(command)...)
		if !strings.Contains(out, "Fix footer") || !strings.Contains(out, "⚠️ .mem/todos/notes.md has no YAML frontmatter") {
			t.Fatalf("mem %s:\n%s", command, out)
		}
	}
	mem(t, mine, "todo", "delete", "fix_footer")
}

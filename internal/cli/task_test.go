package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
)

func TestCompletingTasksAndSpecsCommitsTheRecordSyncsAndPushes(t *testing.T) {
	t.Parallel()
	mine, teammate := sharedProject(t)
	mem(t, mine, "spec", "new", "Search")
	mem(t, mine, "task", "new", "Index", "Build the index.", "--spec", "search")
	mem(t, mine, "task", "new", "Query", "Answer queries.", "--spec", "search")
	mem(t, mine, "spec", "start", "search")
	run(t, teammate, "pull", "--quiet")
	commit(t, teammate, "theirs.go")
	run(t, teammate, "push", "--quiet")

	writeFile(t, mine, "index.go", "package index\n")
	writeFile(t, mine, "index_test.go", "package index\n")
	out := mem(t, mine, "task", "complete", "index", "Built the index; go test passes.", "--all")
	for _, want := range []string{"Committed: Index (every change in the working tree, with the task record)", "✔ Rebased 1 local commit(s) onto origin/dev", "✔ Pushed 1 commit(s) to origin/dev.", "📥 INCOMING", "Test: theirs.go", "Continue with the next task now, without waiting for approval: Query (query)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("task complete output lacks %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "📥 INCOMING") > strings.Index(out, "AGENT INSTRUCTION") {
		t.Fatalf("incoming changes print after the instruction:\n%s", out)
	}
	if run(t, mine, "rev-parse", "HEAD") != run(t, mine, "rev-parse", "origin/dev") {
		t.Fatal("task complete did not push")
	}
	if status := run(t, mine, "status", "--porcelain"); status != "" {
		t.Fatalf("task complete left work uncommitted:\n%s", status)
	}
	if message := run(t, mine, "log", "-1", "--format=%B"); message != "Index\n\nBuilt the index; go test passes.\n\nMem-Task: search/index" {
		t.Fatalf("task commit message = %q", message)
	}
	if files := run(t, mine, "show", "--name-only", "--format=", "HEAD"); !strings.Contains(files, "index.go") || !strings.Contains(files, "index_test.go") || !strings.Contains(files, ".mem/specs/search/tasks/01_index.md") {
		t.Fatalf("the task commit lacks the work or the record:\n%s", files)
	}

	mem(t, mine, "task", "complete", "query", "Answered.")
	out = mem(t, mine, "spec", "complete", "search")
	if !strings.Contains(out, "Committed: Complete spec search") || !strings.Contains(out, "✔ Pushed 1 commit(s) to origin/dev.") {
		t.Fatalf("spec complete output:\n%s", out)
	}
	if status := run(t, mine, "status", "--porcelain"); status != "" {
		t.Fatalf("spec complete left changes uncommitted:\n%s", status)
	}
	run(t, teammate, "pull", "--quiet")
	if files := run(t, teammate, "ls-files", ".mem/specs"); !strings.Contains(files, ".mem/specs/archive/search/spec.md") || strings.Contains(files, ".mem/specs/search/") {
		t.Fatalf("the archived spec did not reach the teammate:\n%s", files)
	}
}

func TestTaskCompletionWithPathsLeavesAnotherSessionsChangesAlone(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "spec", "new", "Search")
	mem(t, mine, "task", "new", "Index", "Build the index.", "--spec", "search")
	mem(t, mine, "spec", "start", "search")
	commit(t, mine, "shared.go")
	run(t, mine, "push", "--quiet")

	writeFile(t, mine, "index/index.go", "package index\n")
	writeFile(t, mine, "index/index_test.go", "package index\n")
	writeFile(t, mine, "forgotten.go", "package index\n")
	writeFile(t, mine, "shared.go", "another session's edit\n")
	run(t, mine, "add", "shared.go")
	out := mem(t, mine, "task", "complete", "index", "Built the index.", "index")

	files := run(t, mine, "show", "--name-only", "--format=", "HEAD")
	if files != ".mem/specs/search/tasks/01_index.md\nindex/index.go\nindex/index_test.go" {
		t.Fatalf("the task commit holds more or less than the named paths and the record:\n%s", files)
	}
	if run(t, mine, "rev-parse", "HEAD") != run(t, mine, "rev-parse", "origin/dev") {
		t.Fatal("task complete did not push")
	}
	if status := run(t, mine, "status", "--porcelain"); status != "M  shared.go\n?? forgotten.go" {
		t.Fatalf("the other changes were not left as they were:\n%s", status)
	}
	listed := "Left uncommitted (not in the paths you named):\n  new:     forgotten.go\n  changed: shared.go"
	if !strings.Contains(out, "Committed: Index (the paths you named, with the task record)") || !strings.Contains(out, listed) || !strings.Contains(out, `git commit -m "Add files missed from Index"`) || !strings.Contains(out, "another session may be working in this checkout") {
		t.Fatalf("task complete output:\n%s", out)
	}
}

func TestSyncPushesLocalCommits(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	commit(t, mine, "parser.go")
	out := mem(t, mine, "sync")
	if !strings.Contains(out, "✔ Pushed 1 commit(s) to origin/dev.") || strings.Contains(out, "⚠️") {
		t.Fatalf("sync output:\n%s", out)
	}
}

func TestSpecCompletionWaitsUntilConflictsAreResolved(t *testing.T) {
	t.Parallel()
	mine, teammate := sharedProject(t)
	mem(t, mine, "spec", "new", "Search")
	mem(t, mine, "task", "new", "Index", "Build the index.", "--spec", "search")
	mem(t, mine, "spec", "start", "search")
	run(t, teammate, "pull", "--quiet")
	writeFile(t, teammate, "README.md", "theirs\n")
	run(t, teammate, "commit", "--quiet", "-am", "Their readme")
	run(t, teammate, "push", "--quiet")

	writeFile(t, mine, "README.md", "mine\n")
	mem(t, mine, "task", "complete", "index", "Rewrote the readme.", "--all")
	err := memErr(t, mine, "spec", "complete", "search")
	if err == nil || !strings.Contains(err.Error(), "spec search cannot be completed until the branch is in step") || !strings.Contains(err.Error(), "behind origin/dev") {
		t.Fatalf("spec complete with an unresolved conflict: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(mine, ".mem", "specs", "search", "spec.md")); statErr != nil {
		t.Fatal("the spec was archived despite the conflict")
	}

	if _, rebaseErr := git.Run(context.Background(), mine, "rebase", "origin/dev"); rebaseErr == nil {
		t.Fatal("the rebase was expected to conflict")
	}
	writeFile(t, mine, "README.md", "both\n")
	run(t, mine, "add", "README.md")
	if _, err := git.RunEnv(context.Background(), mine, []string{"GIT_EDITOR=true"}, "rebase", "--continue"); err != nil {
		t.Fatal(err)
	}
	if out := mem(t, mine, "spec", "complete", "search"); !strings.Contains(out, "Committed: Complete spec search") {
		t.Fatalf("spec complete after resolving:\n%s", out)
	}
}

func TestSpecCompletionNeedsAReachableRemote(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "spec", "new", "Search")
	mem(t, mine, "task", "new", "Index", "Build the index.", "--spec", "search")
	mem(t, mine, "spec", "start", "search")
	mem(t, mine, "task", "complete", "index", "Built.")
	run(t, mine, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	if err := memErr(t, mine, "spec", "complete", "search"); err == nil || !strings.Contains(err.Error(), "could not fetch from origin") {
		t.Fatalf("spec complete without the remote: %v", err)
	}
}

func TestDroppingATaskLetsTheSpecCompleteAndCommitsOnlyTheRecord(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "spec", "new", "Deploy")
	mem(t, mine, "task", "new", "Build", "Build it.", "--spec", "deploy")
	mem(t, mine, "task", "new", "Live check", "Check it on the server.", "--spec", "deploy")
	mem(t, mine, "spec", "start", "deploy")
	mem(t, mine, "task", "complete", "build", "Built.")

	if err := memErr(t, mine, "spec", "complete", "deploy"); err == nil || !strings.Contains(err.Error(), "mem task drop <task>") {
		t.Fatalf("spec complete with a pending task: %v", err)
	}
	writeFile(t, mine, "unrelated.go", "package unrelated\n")
	out := mem(t, mine, "task", "drop", "live_check", "The user checks it by hand after release.")
	for _, want := range []string{"🚫 TASK DROPPED", "2/2, 1 dropped", "Committed: Drop task deploy/live_check", "✔ Pushed 1 commit(s) to origin/dev.", "Run `mem spec complete deploy`"} {
		if !strings.Contains(out, want) {
			t.Fatalf("task drop output lacks %q:\n%s", want, out)
		}
	}
	if files := run(t, mine, "show", "--name-only", "--format=", "HEAD"); files != ".mem/specs/deploy/tasks/02_live_check.md" {
		t.Fatalf("the drop commit holds more than the task record:\n%s", files)
	}
	if message := run(t, mine, "log", "-1", "--format=%B"); strings.Contains(message, "Mem-Task") {
		t.Fatalf("a dropped task is not a work-log checkpoint:\n%s", message)
	}
	if err := memErr(t, mine, "task", "drop", "live_check", "again"); err == nil || !strings.Contains(err.Error(), "already dropped") {
		t.Fatalf("dropping a dropped task: %v", err)
	}
	if out := mem(t, mine, "spec", "show", "deploy"); !strings.Contains(out, "- [~] Live check (live_check), dropped: The user checks it by hand after release.") {
		t.Fatalf("spec show does not show the dropped task:\n%s", out)
	}

	os.Remove(filepath.Join(mine, "unrelated.go"))
	if out := mem(t, mine, "spec", "complete", "deploy"); !strings.Contains(out, "Committed: Complete spec deploy") {
		t.Fatalf("spec complete after the drop:\n%s", out)
	}
}

func TestTaskCompleteLeavesTheTaskOpenWhenItsCommitFails(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "spec", "new", "Search")
	mem(t, mine, "task", "new", "Index", "Build the index.", "--spec", "search")
	if err := memErr(t, mine, "task", "complete", "index", "Built.", "--spec", "search"); err == nil || !strings.Contains(err.Error(), "still a draft") {
		t.Fatalf("completing a task of a draft spec: %v", err)
	}
	if err := memErr(t, mine, "spec", "complete", "search"); err == nil || !strings.Contains(err.Error(), "still a draft") {
		t.Fatalf("completing a draft spec: %v", err)
	}
	mem(t, mine, "spec", "start", "search")

	writeFile(t, mine, "index.go", "package index\n")
	record := filepath.Join(mine, ".mem", "specs", "search", "tasks", "01_index.md")
	before, _ := os.ReadFile(record)
	if err := memErr(t, mine, "task", "complete", "index", "Built.", "indx.go"); err == nil || !strings.Contains(err.Error(), "the task stays open") {
		t.Fatalf("a mistyped path should fail the command: %v", err)
	}
	if after, _ := os.ReadFile(record); string(after) != string(before) {
		t.Fatalf("the task record changed although nothing was committed:\n%s", after)
	}
	if staged := run(t, mine, "diff", "--cached", "--name-only", "--", ".mem"); staged != "" {
		t.Fatalf("the task record was left staged: %s", staged)
	}
	if out := mem(t, mine, "task", "complete", "index", "Built.", "index.go"); !strings.Contains(out, "✅ TASK COMPLETED") || !strings.Contains(out, "Committed: Index") {
		t.Fatalf("the same command with the right path should complete the task:\n%s", out)
	}
}

func TestCompletingASpecWhoseSlugIsAlreadyArchivedTakesAFreeSlug(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "spec", "new", "Auth")
	mem(t, mine, "spec", "start", "auth")
	// A teammate's branch brought in an archived spec of the same slug.
	writeFile(t, mine, ".mem/specs/archive/auth/spec.md", "---\ntitle: Auth\nstatus: completed\ncreated_at: \"2026-01-01T10:00:00+02:00\"\n---\n\nTheirs.\n")
	if out := mem(t, mine, "spec", "complete", "auth"); !strings.Contains(out, "Archived to: .mem/specs/archive/auth_2") {
		t.Fatalf("spec complete output:\n%s", out)
	}
	if out := mem(t, mine, "spec", "new", "Archive"); !strings.Contains(out, "archive_2") {
		t.Fatalf("a spec named after the archive folder would never be listed:\n%s", out)
	}
	if out := mem(t, mine, "spec", "list"); !strings.Contains(out, "archive_2") {
		t.Fatalf("spec list:\n%s", out)
	}
}

func TestTaskCompleteWithoutPathsCommitsOnlyTheRecord(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "spec", "new", "Search")
	mem(t, mine, "task", "new", "Index", "Build the index.", "--spec", "search")
	mem(t, mine, "spec", "start", "search")
	// Another session's work in progress sits in the same checkout.
	writeFile(t, mine, "theirs.go", "package theirs\n")

	if err := memErr(t, mine, "task", "complete", "index", "x", "theirs.go", "--all"); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("--all with paths: %v", err)
	}
	out := mem(t, mine, "task", "complete", "index", "The index was committed earlier.")
	for _, want := range []string{"Committed: Index (the task record alone, since no paths were named)", "Left uncommitted (no paths were named):", "new:     theirs.go", "Only the task record was committed"} {
		if !strings.Contains(out, want) {
			t.Fatalf("task complete output lacks %q:\n%s", want, out)
		}
	}
	if files := run(t, mine, "show", "--name-only", "--format=", "HEAD"); files != ".mem/specs/search/tasks/01_index.md" {
		t.Fatalf("the task's commit holds:\n%s", files)
	}
	if status := run(t, mine, "status", "--porcelain"); status != "?? theirs.go" {
		t.Fatalf("working tree after the commit:\n%s", status)
	}
}

func TestRecordCommandsCommitNothingOnProductionEvenWithoutTheGitHooks(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "spec", "new", "Search")
	mem(t, mine, "task", "new", "Index", "Build the index.", "--spec", "search")
	mem(t, mine, "spec", "start", "search")
	mem(t, mine, "promote", "staging")
	mem(t, mine, "promote", "production")
	// A checkout without mem's hooks, as when Git runs them from another directory.
	run(t, mine, "config", "core.hooksPath", t.TempDir())
	run(t, mine, "switch", "--quiet", "main")
	before := run(t, mine, "rev-parse", "HEAD")

	for _, args := range [][]string{
		{"task", "complete", "index", "Built.", "--spec", "search"},
		{"task", "drop", "index", "Not needed.", "--spec", "search"},
		{"spec", "complete", "search"},
		{"log", "commit"},
	} {
		if err := memErr(t, mine, args...); err == nil || !strings.Contains(err.Error(), "main only moves by promotion") || !strings.Contains(err.Error(), "run this command again") {
			t.Fatalf("mem %s on production: %v", strings.Join(args, " "), err)
		}
	}
	if now := run(t, mine, "rev-parse", "HEAD"); now != before {
		t.Fatal("a record command committed on production")
	}
	if status := run(t, mine, "status", "--porcelain"); status != "" {
		t.Fatalf("a refused command changed records:\n%s", status)
	}
}

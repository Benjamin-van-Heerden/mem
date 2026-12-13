package work

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/project"
)

func TestResolveBySlugOrTitleButNotByTheStartOfASlug(t *testing.T) {
	p := project.Project{Root: t.TempDir()}
	for _, title := range []string{"Add login", "Add login page", "Fix footer"} {
		if _, err := NewTodo(p, title, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	cases := map[string]string{
		"add_login":      "add_login",
		"ADD LOGIN PAGE": "add_login_page",
	}
	for ref, want := range cases {
		got, err := FindTodo(p, ref)
		if err != nil || got.Slug != want {
			t.Errorf("FindTodo(%q) = %q, %v; want %q", ref, got.Slug, err, want)
		}
	}
	// The start of a slug is offered, never acted on: after `add_login` is deleted, a repeated delete must not reach
	// `add_login_page`.
	for _, ref := range []string{"add", "fix", "", " "} {
		if got, err := FindTodo(p, ref); err == nil {
			t.Errorf("FindTodo(%q) = %q; want an error", ref, got.Slug)
		}
	}
	if _, err := FindTodo(p, "add"); err == nil || !strings.Contains(err.Error(), "Did you mean add_login, add_login_page?") {
		t.Errorf("the error for the start of a slug = %v", err)
	}
}

func TestSpecLifecycleKeepsTaskOrderAndArchivesTasks(t *testing.T) {
	p := project.Project{Root: t.TempDir()}
	s, err := NewSpec(p, "Login")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Form", "Auth", "Form"} {
		if _, err := NewTask(s, title, "details"); err != nil {
			t.Fatal(err)
		}
	}
	tasks, _ := Tasks(s)
	var slugs []string
	for _, task := range tasks {
		slugs = append(slugs, task.Slug)
	}
	if strings.Join(slugs, ",") != "form,auth,form_2" {
		t.Fatalf("task order = %v", slugs)
	}
	if _, err := CompleteTask(tasks[0], "done"); err != nil {
		t.Fatal(err)
	}
	if pending, _ := Tasks(s); len(PendingTasks(pending)) != 2 {
		t.Fatal("completion was not persisted")
	}
	if _, err := DropTask(tasks[1], "SSO covers it."); err != nil {
		t.Fatal(err)
	}
	if after, _ := Tasks(s); len(PendingTasks(after)) != 1 || DroppedTasks(after) != 1 || after[1].DropReason() != "SSO covers it." {
		t.Fatalf("drop was not persisted: %+v", after[1])
	}
	archived, err := ArchiveSpec(p, s, SpecCompleted, "")
	if err != nil {
		t.Fatal(err)
	}
	if archived.Dir != filepath.Join(p.Root, ".mem", "specs", "archive", "login") {
		t.Fatalf("archived to %s", archived.Dir)
	}
	if open, _ := Specs(p, false); len(open) != 0 {
		t.Fatal("archived spec still listed as open")
	}
	found, err := FindSpec(p, "login")
	if err != nil || found.Meta.Status != SpecCompleted {
		t.Fatalf("archived spec lookup = %+v, %v", found.Meta, err)
	}
	if moved, _ := Tasks(found); len(moved) != 3 {
		t.Fatal("tasks did not move with the spec")
	}
}

func TestLongTitlesGetShortUniqueSlugs(t *testing.T) {
	p := project.Project{Root: t.TempDir()}
	cases := []struct{ title, want string }{
		{"Logs record facts; log commit closes the session", "logs_record_facts_log_commit"},
		{"Strip the log template's guidance comment", "strip_log_templates_guidance_comment"},
		{"Logs record facts, log commit pushes", "logs_record_facts_log_commit_2"},
		{"The end", "end"},
		{"mem sync catches up mid-session", "mem_sync_catches_up_mid_session"},
		{"Add mem hook compact with a compact digest", "add_mem_hook_compact_digest"},
		{"Update docs and structure for the sync catch-up", "update_docs_structure_sync_catch_up"},
	}
	for _, c := range cases {
		todo, err := NewTodo(p, c.title, "", "")
		if err != nil || todo.Slug != c.want {
			t.Errorf("NewTodo(%q) slug = %q, %v; want %q", c.title, todo.Slug, err, c.want)
		}
	}
	if got, err := FindTodo(p, "Logs record facts, log commit pushes"); err != nil || got.Slug != "logs_record_facts_log_commit_2" {
		t.Errorf("FindTodo by full title = %q, %v", got.Slug, err)
	}
}

func TestNewLogsCarryNoGuidanceAndFinishRemovesAnOlderOne(t *testing.T) {
	p := project.Project{Root: t.TempDir()}
	l, err := NewLog(p, "tester", "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(l.Body, "<!--") || !strings.HasPrefix(l.Body, "# Work Log - {short title}\n\n## Goal") {
		t.Fatalf("new log body:\n%s", l.Body)
	}
	// A log started by mem v0.7.10 and committed by this one.
	l.Body = strings.Replace(l.Body, "\n\n## Goal", "\n\n<!-- A work log records a stretch of work since the previous log, as fact. It is not updated later. Anything still to be done, including blockers and decisions waiting on the user, belongs in a todo, not here. -->\n\n## Goal", 1)
	if err := l.Finish(); err != nil {
		t.Fatal(err)
	}
	logs, _ := Logs(p)
	if len(logs) != 1 || strings.Contains(logs[0].Body, "<!--") || !strings.HasPrefix(logs[0].Body, "# Work Log - {short title}\n\n## Goal") {
		t.Fatalf("finished log body:\n%s", logs[0].Body)
	}
}

func TestUnreviewedTodosClimbOneLevelPerFortnightUpToHigh(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	daysAgo := func(d int) string { return now.AddDate(0, 0, -d).Format(time.RFC3339) }
	cases := []struct {
		name, priority, created, reviewed string
		want                              string
		raised, due                       bool
	}{
		{"fresh medium", "medium", daysAgo(10), "", "medium", false, false},
		{"medium past the window", "medium", daysAgo(20), "", "medium", false, true},
		{"medium a month old", "", daysAgo(30), "", "high", true, true},
		{"low a month old", "low", daysAgo(30), "", "medium", true, true},
		{"low six weeks old", "low", daysAgo(45), "", "high", true, true},
		{"low half a year old stops at high", "low", daysAgo(180), "", "high", true, true},
		{"high stays high", "high", daysAgo(90), "", "high", false, true},
		{"critical stays critical", "critical", daysAgo(90), "", "critical", false, true},
		{"a recent review resets the clock", "low", daysAgo(90), daysAgo(3), "low", false, false},
	}
	for _, c := range cases {
		todo := Todo{Meta: TodoMeta{Priority: c.priority, Created: c.created, Reviewed: c.reviewed}}
		got, raised := todo.EffectivePriority(now)
		if got != c.want || raised != c.raised || todo.DueForReview(now) != c.due {
			t.Errorf("%s: priority %q raised %v due %v; want %q %v %v", c.name, got, raised, todo.DueForReview(now), c.want, c.raised, c.due)
		}
	}
}

func TestTodosSortByEffectivePriorityAndReviewResetsIt(t *testing.T) {
	p := project.Project{Root: t.TempDir()}
	old, _ := NewTodo(p, "Old chore", "", "medium")
	NewTodo(p, "Fresh fix", "", "high")
	NewTodo(p, "Fresh chore", "", "medium")
	old.Meta.Created = time.Now().AddDate(0, 0, -40).Format(time.RFC3339)
	if err := WriteMarkdown(old.Path, old.Meta, old.Body); err != nil {
		t.Fatal(err)
	}
	titles := func() string {
		todos, err := Todos(p)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, todo := range todos {
			names = append(names, todo.Meta.Title)
		}
		return strings.Join(names, ", ")
	}
	// The old chore has climbed to high and has waited longest, so it leads.
	if got := titles(); got != "Old chore, Fresh fix, Fresh chore" {
		t.Fatalf("order = %s", got)
	}
	if _, err := SetTodoPriority(old, "medium"); err != nil {
		t.Fatal(err)
	}
	if got := titles(); got != "Fresh fix, Fresh chore, Old chore" {
		t.Fatalf("order after review = %s", got)
	}
	reviewed, _ := FindTodo(p, "old_chore")
	if label := reviewed.PriorityLabel(time.Now()); label != "medium" || reviewed.DueForReview(time.Now()) {
		t.Fatalf("a reviewed todo shows %q, due %v", label, reviewed.DueForReview(time.Now()))
	}
}

func TestAHandBrokenRecordIsRepairedOrLeftOutWithoutFailingTheListing(t *testing.T) {
	p := project.Project{Root: t.TempDir()}
	if _, err := NewTodo(p, "Fix footer", "", ""); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(p.Path("todos", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A title edited by hand holds a colon; another file lost its frontmatter.
	write("login.md", "---\ntitle: Fix: login redirect\npriority: high\ncreated_at: \"2026-12-01T10:00:00+02:00\"\n---\n\nAfter sign-in.\n")
	write("notes.md", "Just some notes.\n")

	todos, err := Todos(p)
	if err != nil || len(todos) != 2 {
		t.Fatalf("Todos = %d, %v; want the two readable ones", len(todos), err)
	}
	login, err := FindTodo(p, "login")
	if err != nil || login.Meta.Title != "Fix: login redirect" || login.Meta.Priority != "high" || login.Body != "After sign-in.\n" {
		t.Fatalf("the repaired todo = %+v, %v", login, err)
	}
	if lines := Unreadable(p); len(lines) != 1 || lines[0] != ".mem/todos/notes.md has no YAML frontmatter" {
		t.Fatalf("Unreadable = %q", lines)
	}
}

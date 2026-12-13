package work

import (
	"strings"
	"testing"
)

func revision(files map[string]string) Revision {
	return func(path string) ([]byte, bool) {
		data, ok := files[path]
		return []byte(data), ok
	}
}

func front(fields string) string { return "---\n" + fields + "\n---\n\nBody.\n" }

func TestRecordChangesDescribesTheLifecycleOfRecords(t *testing.T) {
	before := map[string]string{
		".mem/todos/flaky_ci.md":              front("title: Flaky CI\nstatus: open"),
		".mem/todos/old_docs.md":              front("title: Old docs\nstatus: open"),
		".mem/specs/login/spec.md":            front("title: Login\nstatus: draft"),
		".mem/specs/login/tasks/01_form.md":   front("title: Form\nstatus: todo"),
		".mem/specs/login/tasks/03_sso.md":    front("title: SSO\nstatus: todo"),
		".mem/specs/search/spec.md":           front("title: Search\nstatus: active\nassigned_to: alice"),
		".mem/specs/search/tasks/01_index.md": front("title: Index\nstatus: completed"),
	}
	after := map[string]string{
		".mem/todos/flaky_ci.md":                      front("title: Flaky CI\nstatus: open"),
		".mem/todos/new_logo.md":                      front("title: New logo\nstatus: open"),
		".mem/specs/login/spec.md":                    front("title: Login\nstatus: active\nassigned_to: bob"),
		".mem/specs/login/tasks/01_form.md":           front("title: Form\nstatus: completed"),
		".mem/specs/login/tasks/02_auth.md":           front("title: Auth\nstatus: todo"),
		".mem/specs/login/tasks/03_sso.md":            front("title: SSO\nstatus: dropped"),
		".mem/specs/archive/search/spec.md":           front("title: Search\nstatus: completed\nassigned_to: alice"),
		".mem/specs/archive/search/tasks/01_index.md": front("title: Index\nstatus: completed"),
		".mem/specs/billing/spec.md":                  front("title: Billing\nstatus: draft"),
		".mem/specs/billing/tasks/01_plans.md":        front("title: Plans\nstatus: todo"),
	}
	var paths []string
	for _, files := range []map[string]string{before, after} {
		for path := range files {
			paths = append(paths, path)
		}
	}
	got := strings.Join(RecordChanges(paths, revision(before), revision(after)), "\n")
	want := strings.Join([]string{
		"Spec drafted: Billing",
		"Spec started by bob: Login",
		"Spec completed: Search",
		"Task completed in login: Form",
		"Task added to login: Auth",
		"Task dropped in login: SSO",
		"Todo opened: New logo",
		"Todo closed: Old docs",
	}, "\n")
	if got != want {
		t.Fatalf("changes:\n%s\nwant:\n%s", got, want)
	}
}

func TestATaskAddedToASpecThatDidNotChangeIsReported(t *testing.T) {
	spec := ".mem/specs/billing/spec.md"
	task := ".mem/specs/billing/tasks/02_refunds.md"
	before := map[string]string{spec: front("title: Billing\nstatus: active")}
	after := map[string]string{spec: before[spec], task: front("title: Refunds\nstatus: todo")}
	// Only the task file changed, as after `mem task new`.
	if got := RecordChanges([]string{task}, revision(before), revision(after)); len(got) != 1 || got[0] != "Task added to billing: Refunds" {
		t.Fatalf("changes = %q", got)
	}
	// A task that arrives together with its new spec is part of "Spec drafted".
	if got := RecordChanges([]string{spec, task}, revision(nil), revision(after)); len(got) != 1 || got[0] != "Spec drafted: Billing" {
		t.Fatalf("changes for a new spec = %q", got)
	}
}

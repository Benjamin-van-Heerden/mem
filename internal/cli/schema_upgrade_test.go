package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestOnboardUpgradesASchema2ProjectsChecksAndRunnables(t *testing.T) {
	t.Parallel()
	mine, teammate := sharedProject(t)
	config := filepath.Join(mine, ".mem", "config.toml")
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, mine, ".mem/config.toml", strings.Replace(string(data), "schema = 5", "schema = 2", 1)+"\n[precommit]\ncommands = ['git rev-parse HEAD']\n")
	writeFile(t, mine, ".mem/runnables/routes", "#!/bin/sh\necho 'GET /orders'\n")
	if err := os.Chmod(filepath.Join(mine, ".mem", "runnables", "routes"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, mine, ".mem/runnables/notes.txt", "never ran\n")
	run(t, mine, "add", "--all")
	run(t, mine, "commit", "--quiet", "-m", "A project from schema 2")
	run(t, mine, "push", "--quiet")

	if out := mem(t, mine, "check"); !strings.Contains(out, "✔ git rev-parse HEAD") {
		t.Fatalf("a project not yet upgraded should still run its checks:\n%s", out)
	}
	out := mem(t, mine, "onboard", "--offline")
	if !strings.Contains(out, "Upgraded the project format to schema 5.") {
		t.Fatalf("onboard did not upgrade:\n%s", out)
	}
	if runtime.GOOS != "windows" && !strings.Contains(out, "GET /orders") {
		t.Fatalf("the migrated runnable did not run:\n%s", out)
	}
	// Windows keeps no executable bit, so there the upgrade lists every file, including the one that never ran.
	listed, skipped := "routes = '.mem/runnables/routes'", "not listed: `notes.txt`."
	if runtime.GOOS == "windows" {
		listed, skipped = "'notes.txt' = '.mem/runnables/notes.txt'\nroutes = '.mem/runnables/routes'", "as before: `notes.txt`, `routes`."
	}
	upgraded, _ := os.ReadFile(config)
	for _, want := range []string{"[checks]", "git rev-parse HEAD", "[runnables]\n" + listed} {
		if !strings.Contains(string(upgraded), want) {
			t.Fatalf("config after the upgrade lacks %q:\n%s", want, upgraded)
		}
	}
	if strings.Contains(string(upgraded), "[precommit]") || runtime.GOOS != "windows" && strings.Contains(string(upgraded), "notes.txt") {
		t.Fatalf("config after the upgrade:\n%s", upgraded)
	}
	if !strings.Contains(out, "Critical todos are open: Review the runnables moved into the config (review_runnables_config).") {
		t.Fatalf("onboard does not lead with the critical review todo:\n%s", out)
	}

	mem(t, mine, "sync")
	run(t, teammate, "pull", "--quiet")
	todo, err := os.ReadFile(filepath.Join(teammate, ".mem", "todos", "review_runnables_config.md"))
	if err != nil {
		t.Fatalf("the review todo was not committed and shared: %v", err)
	}
	if !strings.Contains(string(todo), "`routes`") || !strings.Contains(string(todo), skipped) {
		t.Fatalf("review todo:\n%s", todo)
	}
	if out := mem(t, teammate, "todo", "show", "review_runnables_config"); !strings.Contains(out, "Review the runnables moved into the config") {
		t.Fatalf("mem cannot read the review todo:\n%s", out)
	}
}

func TestOnboardMakesARunnablesReviewFromSchema3Critical(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	config := filepath.Join(mine, ".mem", "config.toml")
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	// mem v0.15.0 wrote this todo without a priority.
	writeFile(t, mine, ".mem/config.toml", strings.Replace(string(data), "schema = 5", "schema = 3", 1))
	writeFile(t, mine, ".mem/todos/review_runnables_config.md", "---\ntitle: Review the runnables moved into the config\ncreated_at: \"2026-11-14T09:00:00+02:00\"\n---\n\nGo through them.\n")
	run(t, mine, "add", "--all")
	run(t, mine, "commit", "--quiet", "-m", "A project upgraded by v0.15.0")
	run(t, mine, "push", "--quiet")

	if out := mem(t, mine, "onboard", "--offline"); !strings.Contains(out, "Critical todos are open: Review the runnables moved into the config") {
		t.Fatalf("onboard does not lead with the review todo:\n%s", out)
	}
	todo, _ := os.ReadFile(filepath.Join(mine, ".mem", "todos", "review_runnables_config.md"))
	if string(todo) != "---\ntitle: Review the runnables moved into the config\npriority: critical\ncreated_at: \"2026-11-14T09:00:00+02:00\"\n---\n\nGo through them.\n" {
		t.Fatalf("todo after the upgrade:\n%s", todo)
	}
	if status := run(t, mine, "status", "--porcelain"); status != "" {
		t.Fatalf("the upgrade was not committed:\n%s", status)
	}
}

// asSchema4 rewrites a project's config to schema 4, as mem v0.18 left it.
func asSchema4(t *testing.T, root string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".mem", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, ".mem/config.toml", strings.Replace(string(data), "schema = 5", "schema = 4", 1))
}

func TestOnboardAsksToReshapeAStructureDocWrittenToTheOldTemplate(t *testing.T) {
	t.Parallel()
	mine, teammate := sharedProject(t)
	asSchema4(t, mine)
	writeFile(t, mine, ".mem/structure.md", "# Codebase and Structure\n\n## Key Modules\n\n- **`internal/cli`**: `New`, `app`, `publish`, `table`, and every helper they call.\n")
	run(t, mine, "add", "--all")
	run(t, mine, "commit", "--quiet", "-m", "A project from schema 4")
	run(t, mine, "push", "--quiet")

	out := mem(t, mine, "onboard", "--offline")
	if !strings.Contains(out, "Critical todos are open: Reshape the structure doc into a map (reshape_structure_doc).") {
		t.Fatalf("onboard does not lead with the reshape todo:\n%s", out)
	}
	if status := run(t, mine, "status", "--porcelain"); status != "" {
		t.Fatalf("the upgrade was not committed:\n%s", status)
	}
	mem(t, mine, "sync")
	run(t, teammate, "pull", "--quiet")
	todo, err := os.ReadFile(filepath.Join(teammate, ".mem", "todos", "reshape_structure_doc.md"))
	if err != nil || !strings.Contains(string(todo), "priority: critical") || !strings.Contains(string(todo), "Common Changes: typical changes") {
		t.Fatalf("the reshape todo did not reach the teammate (%v):\n%s", err, todo)
	}
}

func TestOnlyOldStructureDocsInGitProjectsAreAskedToReshape(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{"no doc": "", "a doc with Common Changes": "# Codebase and Structure\n\n## Data Flow\n\n- a → b\n\n## Common Changes\n\n- Add a command → `cli/`\n"} {
		mine, _ := sharedProject(t)
		asSchema4(t, mine)
		if doc != "" {
			writeFile(t, mine, ".mem/structure.md", doc)
		}
		mem(t, mine, "onboard", "--offline")
		if _, err := os.Stat(filepath.Join(mine, ".mem", "todos", "reshape_structure_doc.md")); err == nil {
			t.Errorf("%s: a reshape todo was recorded", name)
		}
	}

	folder := t.TempDir()
	mem(t, folder, "init", "--folder", "--name", "work", "--description", "Our documents")
	writeFile(t, folder, ".mem/structure.md", "# Folder\n\n## Layout\n\nclients/<client>/\n")
	asSchema4(t, folder)
	mem(t, folder, "onboard", "--offline")
	if _, err := os.Stat(filepath.Join(folder, ".mem", "todos", "reshape_structure_doc.md")); err == nil {
		t.Error("a folder project was asked to reshape its structure doc")
	}
}

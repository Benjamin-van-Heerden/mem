package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExcerptCutsAtAParagraphOutsideCodeAndNamesWhatItLeavesOut(t *testing.T) {
	t.Parallel()
	body := "# Title\n\n## Overview\n\nFirst paragraph.\n\n```\ncode\n\nmore code\n```\n\n## Goals\n\n" + strings.Repeat("goal\n", 50) + "\n## Notes\n\nA note.\n"
	if shown, omitted := excerpt(body, len(body)); shown != strings.TrimSpace(body) || omitted != "" {
		t.Fatalf("a body within the limit is not returned whole: %q, %q", shown, omitted)
	}

	shown, omitted := excerpt(body, strings.Index(body, "more code"))
	if shown != "# Title\n\n## Overview\n\nFirst paragraph." || omitted != "63 more line(s): the rest of Overview, Goals, Notes" {
		t.Fatalf("a limit inside a code block should cut before the block:\n%q\n%q", shown, omitted)
	}

	shown, omitted = excerpt(body, strings.Index(body, "goal\n")+12)
	if !strings.HasSuffix(shown, "more code\n```") || omitted != "57 more line(s): Goals, Notes" {
		t.Fatalf("a section cut right after its heading should be left out whole:\n%q\n%q", shown, omitted)
	}
}

func TestOnboardShowsALongActiveSpecAsADigestAndCutsALongLog(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	mem(t, mine, "spec", "new", "Search")
	mem(t, mine, "task", "new", "Index", "Build the index.", "--spec", "search")
	mem(t, mine, "task", "new", "Query", "Answer queries.", "--spec", "search")
	mem(t, mine, "spec", "start", "search")

	if out := onboardContext(t, mine); !strings.Contains(out, "Build the index.") || !strings.Contains(out, "Answer queries.") || strings.Contains(out, "✂️") {
		t.Fatalf("a short active spec should be shown whole, with every pending task:\n%s", out)
	}

	spec := filepath.Join(mine, ".mem", "specs", "search", "spec.md")
	data, _ := os.ReadFile(spec)
	long := string(data) + "\n## Technical Approach\n\n" + strings.Repeat("A paragraph of the approach.\n\n", 500) + "## Notes\n\nA note at the end.\n"
	if err := os.WriteFile(spec, []byte(long), 0o644); err != nil {
		t.Fatal(err)
	}
	body := "# Work Log - Big\n\n## Goal\n\nA goal.\n\n## What Was Accomplished\n\n" + strings.Repeat("A paragraph of the work.\n\n", 400) + "## Notes\n\nThe last note.\n"
	writeFile(t, mine, ".mem/logs/test_user_big.md", "---\ncreated_at: \""+time.Now().Format(time.RFC3339)+"\"\nuser: test_user\n---\n"+body)

	out := onboardContext(t, mine)
	for _, want := range []string{
		"Technical Approach, Notes. Read all of it with `mem spec show search` before working on this spec.",
		"Build the index.",
		"- [ ] Query (query)",
		"Only the next pending task is described here: `mem spec show search` describes the others.",
		"the rest of What Was Accomplished, Notes. Read all of it with `mem log show test_user_big` when the work needs it.",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("onboard lacks %q:\n%s", want, out)
		}
	}
	for _, hidden := range []string{"A note at the end.", "Answer queries.", "The last note."} {
		if strings.Contains(out, hidden) {
			t.Fatalf("onboard still shows %q of a long record:\n%s", hidden, out)
		}
	}
	if out := mem(t, mine, "spec", "show", "search"); !strings.Contains(out, "A note at the end.") || !strings.Contains(out, "Answer queries.") || strings.Contains(out, "✂️") {
		t.Fatalf("spec show should print all of the spec:\n%s", out)
	}
}

func TestOnboardFlagsLongDocsAndALongStructureDoc(t *testing.T) {
	t.Parallel()
	mine, _ := sharedProject(t)
	writeFile(t, mine, ".mem/docs/rules.md", "# Rules\n\nShort.\n")
	writeFile(t, mine, ".mem/structure.md", "# Codebase and Structure\n\nSmall.\n")
	if out := onboardContext(t, mine); strings.Contains(out, "⚠️ Long") || strings.Contains(out, "read it in parts") || strings.Contains(out, "condense") {
		t.Fatalf("short documents are flagged:\n%s", out)
	}

	writeFile(t, mine, ".mem/docs/guide.md", "# Guide\n\n"+strings.Repeat("A line of guidance.\n", 700))
	writeFile(t, mine, ".mem/structure.md", "# Codebase and Structure\n\n"+strings.Repeat("A line about a module.\n", 1800))
	out := onboardContext(t, mine)
	for _, want := range []string{
		"⚠️ Long: this doc is about 41 KB, and every session reads all of it.",
		"⚠️ Long: these docs take about 14 KB of every session's context (guide.md 14 KB, rules.md 1 KB).",
		"Mention that the structure doc has grown to about 41 KB, which every session reads in full, and offer to condense it to a map.",
		"Tell the user that the project docs take about 14 KB of every session's context, and offer to shorten them or to move guides that matter only for some tasks into skills.",
		"If yours does, read it in parts of a few hundred lines",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("onboard lacks %q:\n%s", want, out[:min(len(out), 4000)])
		}
	}
}

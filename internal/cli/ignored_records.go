package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/Benjamin-van-Heerden/mem/internal/agentsmd"
	"github.com/Benjamin-van-Heerden/mem/internal/git"
)

// ignoreRuleFix says how to repair a .gitignore rule that also matches mem's files.
const ignoreRuleFix = "Change that rule so it no longer matches .mem/ (a bare `logs/`, for example, also matches .mem/logs/; `/logs/` matches only the top-level folder)"

// recordProbes are paths standing for the files mem commits under .mem/: a rule that ignores the probe ignores what
// mem writes at that place.
var recordProbes = []struct{ probe, place string }{
	{".mem/config.toml", ".mem/config.toml"},
	{".mem/structure.md", ".mem/structure.md"},
	{agentsmd.Readme.Path, agentsmd.Readme.Path},
	{agentsmd.InstallGuide.Path, agentsmd.InstallGuide.Path},
	{".mem/docs/doc.md", ".mem/docs/"},
	{".mem/runnables/runnable", ".mem/runnables/"},
	{".mem/specs/spec/spec.md", ".mem/specs/"},
	{".mem/todos/todo.md", ".mem/todos/"},
	{".mem/logs/log.md", ".mem/logs/"},
}

// ignoredRecords warns about each ignore rule that keeps mem's committed files out of Git. Such a rule is usually
// meant for something else, and nothing else reports it: an ignored record never shows in git status.
func ignoredRecords(ctx context.Context, root string) []string {
	args := []string{"check-ignore", "--verbose", "--"}
	for _, r := range recordProbes {
		args = append(args, r.probe)
	}
	// check-ignore exits with an error when no path is ignored, and skips paths that are already tracked.
	out, err := git.Run(ctx, root, args...)
	if err != nil {
		return nil
	}
	var rules []string
	places := map[string][]string{}
	for _, line := range strings.Split(out, "\n") {
		rule, probe, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "\t")
		if !ok {
			continue
		}
		for _, r := range recordProbes {
			if r.probe != probe {
				continue
			}
			if _, seen := places[rule]; !seen {
				rules = append(rules, rule)
			}
			places[rule] = append(places[rule], r.place)
		}
	}
	var lines []string
	for _, rule := range rules {
		lines = append(lines, fmt.Sprintf("⚠️ Git ignores %s (%s), so what mem writes there is never committed or shared. Tell the user. %s.", strings.Join(places[rule], ", "), rule, ignoreRuleFix))
	}
	return lines
}

package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/output"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
)

// A branch that has not moved for this long has probably been forgotten. Specs and todos that stood still are
// raised under 🧹 QUEUE instead (queue.go).
const staleBranch = 14 * 24 * time.Hour

// writeStaleness lists branches that have probably stopped being true, and reports whether it listed anything.
func writeStaleness(ctx context.Context, out io.Writer, p project.Project, now time.Time) bool {
	lines := staleBranches(ctx, p, now)
	if len(lines) == 0 {
		return false
	}
	output.Section(out, "⏳ CHECK THESE")
	for _, line := range lines {
		fmt.Fprintln(out, "- "+line)
	}
	return true
}

// staleBranches lists remote branches that are not merged into development and have had no commit for a while.
func staleBranches(ctx context.Context, p project.Project, now time.Time) []string {
	g := p.Config.Git
	out, err := git.Run(ctx, p.Root, "for-each-ref", "--no-merged="+g.Remote+"/"+g.Development, "--format=%(refname:short)%09%(committerdate:unix)%09%(authorname)", "refs/remotes/"+g.Remote+"/")
	if err != nil {
		return nil
	}
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			continue
		}
		branch := strings.TrimPrefix(fields[0], g.Remote+"/")
		if branch == "HEAD" || branch == g.Remote || branch == g.Development || g.Guarded(branch) || branch == g.Base || strings.HasPrefix(branch, "promotion/") {
			continue
		}
		unix, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || now.Sub(time.Unix(unix, 0)) <= staleBranch {
			continue
		}
		lines = append(lines, fmt.Sprintf("Branch %s is not merged into %s and has had no commit for %s (last by %s). Merge it, delete it, or keep it?", fields[0], g.Development, days(now.Sub(time.Unix(unix, 0))), fields[2]))
	}
	return lines
}

func days(d time.Duration) string {
	if n := int(d.Hours() / 24); n != 1 {
		return fmt.Sprintf("%d days", n)
	}
	return "1 day"
}

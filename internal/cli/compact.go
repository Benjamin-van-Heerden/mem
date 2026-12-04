package cli

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/checkpoint"
	"github.com/Benjamin-van-Heerden/mem/internal/converge"
	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/output"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/templates"
	"github.com/Benjamin-van-Heerden/mem/internal/work"
	"github.com/spf13/cobra"
)

// digestCommitLimit and digestRecordLimit keep the compaction digest small; `mem sync` has the full report.
const (
	digestCommitLimit = 5
	digestRecordLimit = 10
)

// compactHookCommand runs after Claude Code compacts a conversation. Its stdout
// joins the agent's context, next to the compaction summary: it brings the
// checkout up to date, pushes committed work when that is safe, and adds the
// shared state the summary cannot know.
func (a *app) compactHookCommand() *cobra.Command {
	return &cobra.Command{
		Use:  "compact",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if underCursor() {
				return nil
			}
			out := cmd.OutOrStdout()
			if p, err := a.project(cmd); err == nil && p.Folder() {
				since, _ := workSince(cmd, p, "")
				writeFolderDigest(out, since)
				return nil
			}
			c, err := a.catchUp(cmd)
			if err != nil {
				// Never disturb compaction; a failed catch-up is one line of context.
				fmt.Fprintf(out, "mem could not sync this checkout after compaction (%v). Run `mem sync` when convenient.\n", err)
				return nil
			}
			// A compaction is a natural sync point in a long session; Push only acts when mem sync would.
			c.report = converge.Push(cmd.Context(), c.p, c.report)
			user, err := a.user(cmd, c.p)
			if err != nil {
				user = ""
			}
			var since checkpoint.Work
			if user != "" {
				since, _ = checkpoint.Since(cmd.Context(), c.p, user, git.UserEmail(cmd.Context(), c.p.Root))
			}
			var finished []work.Spec
			if user != "" {
				// The digest never fails, so an unreadable queue only loses the reminder.
				if q, err := readQueue(cmd.Context(), c.p, user, time.Now()); err == nil {
					finished = q.finished
				}
			}
			writeDigest(out, c, user, since, finished)
			return nil
		},
	}
}

// writeDigest prints the shared state after a compaction; since is the user's work since their last work log or
// completed task, and finished the user's specs whose tasks are all closed.
func writeDigest(out io.Writer, c catchUp, user string, since checkpoint.Work, finished []work.Spec) {
	output.Section(out, "🔄 MEM AFTER COMPACTION")
	fmt.Fprintln(out, "mem synced this checkout with the shared codebase. The compaction summary holds this session's progress; this is the shared state.")
	fmt.Fprintln(out)
	r := c.report
	branch := r.Branch
	if branch == "" {
		branch = "(detached HEAD)"
	}
	if r.Upstream != "" {
		branch += fmt.Sprintf(" (tracking %s: %d ahead, %d behind)", r.Upstream, r.Ahead, r.Behind)
	}
	if r.Dirty {
		branch += ", with uncommitted changes"
	}
	fmt.Fprintln(out, "Branch: "+branch)
	for _, line := range r.Done {
		fmt.Fprintln(out, "✔ "+line)
	}
	writeWorkDigest(out, c.p, user)
	if len(finished) > 0 {
		fmt.Fprintln(out, "Finished specs, still open: "+specNames(finished))
	}
	if since.Commits > 0 || since.Files > 0 {
		fmt.Fprintln(out, "Work log: "+checkpoint.MidTurnLine(since))
	}
	// The digest never fails, so an unreadable setup file only loses the reminder.
	_, setup, _ := readSetup(c.p)
	if setup.present {
		fmt.Fprintln(out, setupDigestLine(setup))
	}

	in := c.incoming
	if len(in.commits) > 0 {
		fmt.Fprintf(out, "\nNew on %s since the last fetch:\n", in.upstream)
		shown := in.commits[:min(len(in.commits), digestCommitLimit)]
		for _, commit := range shown {
			fmt.Fprintln(out, "  "+commit)
		}
		if more := len(in.commits) - len(shown) + in.more; more > 0 {
			fmt.Fprintf(out, "  … and %d more\n", more)
		}
		if len(in.records) > 0 {
			fmt.Fprintln(out, "Work records:")
		}
		for i, line := range in.records {
			if i == digestRecordLimit {
				fmt.Fprintf(out, "  … and %d more record change(s) (`mem sync` lists them)\n", len(in.records)-i)
				break
			}
			fmt.Fprintln(out, "  "+line)
		}
	}
	for _, line := range c.templates {
		fmt.Fprintln(out, line)
	}
	changed := renderKnowledgeChanges(out, c.before, c.after)
	for _, line := range r.Nudges {
		fmt.Fprintln(out, "⚠️ "+line)
	}

	lines := []string{
		"Continue with the work in progress from the compaction summary.",
		retitleSession(),
	}
	if setup.present {
		lines = append(lines, "Continue the setup in "+templates.SetupPath+".")
	}
	if len(in.commits) > 0 {
		lines = append(lines, "Check whether the incoming changes above bear on it.")
	}
	if changed {
		lines = append(lines, "Follow the changed memories above for the rest of this session.")
	}
	if since.Level() == checkpoint.Due {
		lines = append(lines, "Write a work log for the work since your last one at the next natural stopping point (`mem log new`), while the compaction summary still holds it.")
	}
	if line := finishedSpecsLine(finished); line != "" {
		lines = append(lines, line)
	}
	if len(r.Nudges) > 0 || hasWarning(c.templates) {
		lines = append(lines, "Tell the user about each ⚠️ item above.")
	}
	if hasTemplateTodo(c.templates) {
		lines = append(lines, "Tell the user about each 📌 item above at the next natural stopping point: its todo asks for the existing code to be checked against a new template convention, or changed as a template change note describes.")
	}
	output.Instruction(out, strings.Join(lines, " "))
}

// writeFolderDigest is the digest for a folder project, where there is nothing to bring up to date.
func writeFolderDigest(out io.Writer, since checkpoint.Work) {
	output.Section(out, "🔄 MEM AFTER COMPACTION")
	fmt.Fprintln(out, "The compaction summary holds this session's progress.")
	if since.Files > 0 {
		fmt.Fprintln(out, "Work log: "+checkpoint.MidTurnLine(since))
	}
	lines := []string{"Continue with the work in progress from the compaction summary.", retitleSession()}
	if since.Level() == checkpoint.Due {
		lines = append(lines, "Write a work log for the work since your last one at the next natural stopping point (`mem log new`), while the compaction summary still holds it.")
	}
	output.Instruction(out, strings.Join(lines, " "))
}

// writeWorkDigest names the user's active spec with its next task.
func writeWorkDigest(out io.Writer, p project.Project, user string) {
	if user == "" {
		return
	}
	specs, _ := work.Specs(p, false)
	for _, s := range specs {
		if s.Meta.Status != work.SpecActive || s.Meta.AssignedTo != user {
			continue
		}
		tasks, _ := work.Tasks(s)
		pending := work.PendingTasks(tasks)
		line := fmt.Sprintf("Active spec: %s (%s), %d of %d task(s) done", s.Meta.Title, s.Slug, len(tasks)-len(pending), len(tasks))
		if len(pending) > 0 {
			line += fmt.Sprintf("; next: %s (%s)", pending[0].Meta.Title, pending[0].Slug)
		}
		fmt.Fprintln(out, line)
	}
}

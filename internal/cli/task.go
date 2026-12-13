package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Benjamin-van-Heerden/mem/internal/checkpoint"
	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/output"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/work"
	"github.com/spf13/cobra"
)

func (a *app) taskCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "task", Short: "Manage the ordered tasks of a spec"}
	cmd.AddCommand(a.taskNew(), a.taskList(), a.taskComplete(), a.taskDrop())
	return cmd
}

// taskSpec resolves --spec, defaulting to the user's single active spec.
func (a *app) taskSpec(cmd *cobra.Command, p project.Project, ref string) (work.Spec, error) {
	if ref != "" {
		return work.FindSpec(p, ref)
	}
	user, err := a.user(cmd, p)
	if err != nil {
		return work.Spec{}, err
	}
	s, ok, err := work.ActiveSpecFor(p, user)
	if err != nil {
		return work.Spec{}, err
	}
	if !ok {
		return work.Spec{}, errors.New("pass --spec <spec>; it can only be omitted when exactly one active spec is assigned to you")
	}
	return s, nil
}

func (a *app) taskNew() *cobra.Command {
	var specRef string
	cmd := &cobra.Command{
		Use:   "new <title> [description]",
		Short: "Add a task to a spec",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			s, err := a.taskSpec(cmd, p, specRef)
			if err != nil {
				return err
			}
			if s.Archived() {
				return fmt.Errorf("spec %s is %s", s.Slug, s.Meta.Status)
			}
			description := ""
			if len(args) == 2 {
				description = args[1]
			}
			t, err := work.NewTask(s, args[0], description)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			output.Section(out, "📌 TASK CREATED")
			fmt.Fprintf(out, "Task: %s (%s)\nSpec: %s\nFile: %s\n", t.Meta.Title, t.Slug, s.Slug, p.Rel(t.Path))
			return nil
		},
	}
	cmd.Flags().StringVar(&specRef, "spec", "", "Spec to add the task to (defaults to your single active spec)")
	return cmd
}

func (a *app) taskList() *cobra.Command {
	var specRef string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the tasks of a spec",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			s, err := a.taskSpec(cmd, p, specRef)
			if err != nil {
				return err
			}
			tasks, err := work.Tasks(s)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			output.Section(out, "📌 TASKS: "+s.Meta.Title)
			if len(tasks) == 0 {
				fmt.Fprintln(out, "No tasks yet.")
				return nil
			}
			rows := [][]string{{"SLUG", "STATUS", "TITLE"}}
			for _, t := range tasks {
				rows = append(rows, []string{t.Slug, t.Meta.Status, t.Meta.Title})
			}
			table(out, rows)
			return nil
		},
	}
	cmd.Flags().StringVar(&specRef, "spec", "", "Spec to list (defaults to your single active spec)")
	return cmd
}

func (a *app) taskComplete() *cobra.Command {
	var specRef string
	var all bool
	cmd := &cobra.Command{
		Use:   "complete <task> <notes> [<path>...]",
		Short: "Mark a task completed, commit the work with it, sync and push",
		Long:  "Marks the task completed with notes on what was done and how it was verified, then commits the task's work together with the task record: the task title is the commit subject, the notes its body. Name the files and directories changed for the task, relative to the repository root: the commit holds them, and the changes left uncommitted are listed. Without paths only the task record is committed, for a task whose work is already committed. `--all` commits every change in the working tree instead (ignored files excepted), which takes another session's changes along when one works in the same checkout. The branch is then brought up to date with its upstream and pushed, as `mem sync` does. In a single-branch project the project's checks ([checks] in .mem/config.toml) run first, and a failure leaves the task open.",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			if err := commitBranch(cmd.Context(), p); err != nil {
				return err
			}
			s, err := a.taskSpec(cmd, p, specRef)
			if err != nil {
				return err
			}
			t, err := work.FindTask(s, args[0])
			if err != nil {
				return err
			}
			if t.Closed() {
				return fmt.Errorf("task %s is already %s", t.Slug, t.Meta.Status)
			}
			if all && len(args) > 2 {
				return errors.New("--all commits every change in the working tree, so it takes no paths: name the paths or pass --all, not both")
			}
			if err := openForTasks(s, true); err != nil {
				return err
			}
			// A single-branch project has no promotion to run its checks, so finished work is checked here.
			if p.Config.Git.SingleBranch {
				if err := runChecks(cmd.Context(), cmd.OutOrStdout(), p, "run `mem task complete "+t.Slug+"` again with the same notes and paths"); err != nil {
					return err
				}
			}
			record, err := os.ReadFile(t.Path)
			if err != nil {
				return err
			}
			if t, err = work.CompleteTask(t, args[1]); err != nil {
				return err
			}
			var committed bytes.Buffer
			nudges, err := commitTask(cmd.Context(), &committed, p, s, t, args[1], args[2:], all)
			if err != nil {
				// The record goes back to what it was, so the task stays open and the command can be run again.
				if restoreErr := os.WriteFile(t.Path, record, 0o644); restoreErr != nil {
					return fmt.Errorf("the task's work could not be committed (%v), and its record could not be put back (%v): tell the user", err, restoreErr)
				}
				git.Run(cmd.Context(), p.Root, "reset", "--quiet", "--", p.Rel(t.Path))
				return fmt.Errorf("the task's work could not be committed, so the task stays open: %v.\nCheck the paths, which are relative to the repository root, and run the command again", err)
			}
			tasks, err := work.Tasks(s)
			if err != nil {
				return err
			}
			pending := work.PendingTasks(tasks)
			out := cmd.OutOrStdout()
			output.Section(out, "✅ TASK COMPLETED")
			fmt.Fprintf(out, "Task: %s (%s)\nSpec: %s — %s tasks done\n", t.Meta.Title, t.Slug, s.Slug, progress(tasks))
			out.Write(committed.Bytes())
			return a.afterTask(cmd, p, s, pending, nudges)
		},
	}
	cmd.Flags().StringVar(&specRef, "spec", "", "Spec the task belongs to (defaults to your single active spec)")
	cmd.Flags().BoolVar(&all, "all", false, "Commit every change in the working tree instead of named paths")
	return cmd
}

func (a *app) taskDrop() *cobra.Command {
	var specRef string
	cmd := &cobra.Command{
		Use:   "drop <task> <reason>",
		Short: "Record that the user decided a task will not be done",
		Long:  "Marks the task dropped with the reason, so its spec can be completed without it. The user decides to drop a task: an agent proposes it and never drops one on its own. Only the task record is committed, then the branch is brought up to date and pushed, as `mem sync` does.",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			if err := commitBranch(cmd.Context(), p); err != nil {
				return err
			}
			s, err := a.taskSpec(cmd, p, specRef)
			if err != nil {
				return err
			}
			t, err := work.FindTask(s, args[0])
			if err != nil {
				return err
			}
			if t.Closed() {
				return fmt.Errorf("task %s is already %s", t.Slug, t.Meta.Status)
			}
			if err := openForTasks(s, false); err != nil {
				return err
			}
			if strings.TrimSpace(args[1]) == "" {
				return errors.New("give the reason the task will not be done")
			}
			if t, err = work.DropTask(t, args[1]); err != nil {
				return err
			}
			tasks, err := work.Tasks(s)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			output.Section(out, "🚫 TASK DROPPED")
			fmt.Fprintf(out, "Task: %s (%s)\nReason: %s\nSpec: %s — %s tasks done\n", t.Meta.Title, t.Slug, t.DropReason(), s.Slug, progress(tasks))
			message := fmt.Sprintf("Drop task %s/%s\n\n%s", s.Slug, t.Slug, t.DropReason())
			nudges := commitRecord(cmd.Context(), out, p, message, p.Rel(t.Path))
			return a.afterTask(cmd, p, s, work.PendingTasks(tasks), nudges)
		},
	}
	cmd.Flags().StringVar(&specRef, "spec", "", "Spec the task belongs to (defaults to your single active spec)")
	return cmd
}

// afterTask shares the closed task and names what comes next: the next pending task, or completing the spec.
func (a *app) afterTask(cmd *cobra.Command, p project.Project, s work.Spec, pending []work.Task, nudges []string) error {
	out := cmd.OutOrStdout()
	if len(pending) > 0 {
		fmt.Fprintln(out, "\nRemaining:")
		for _, r := range pending {
			fmt.Fprintf(out, "  - %s (%s)\n", r.Meta.Title, r.Slug)
		}
		next := pending[0]
		output.Section(out, "➡️ NEXT TASK: "+next.Meta.Title)
		fmt.Fprintln(out, strings.TrimSpace(next.Body))
	}
	lines, err := a.share(cmd, nudges)
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		next := pending[0]
		output.Instruction(out, append(lines, fmt.Sprintf("Continue with the next task now, without waiting for approval: %s (%s), described above. The spec with its full context: `mem spec show %s`.", next.Meta.Title, next.Slug, s.Slug))...)
		return nil
	}
	output.Instruction(out, append(lines,
		"All tasks are done.",
		fmt.Sprintf("1. Check every Success Criterion in %s against the actual code and fix any gaps.", p.Rel(s.Path())),
		fmt.Sprintf("2. Run `mem spec complete %s`.", s.Slug),
	)...)
	return nil
}

// commitTask commits the task's work together with its record: the given paths; with all, everything changed in
// the working tree, ignored files excepted; with neither, the record alone. Paths keep another session's changes in
// the same checkout out of the commit; what is left uncommitted is listed so the agent can add files it forgot. The
// Mem-Task trailer marks the commit as a checkpoint for the work-log count.
func commitTask(ctx context.Context, out io.Writer, p project.Project, s work.Spec, t work.Task, notes string, paths []string, all bool) ([]string, error) {
	message := fmt.Sprintf("%s\n\n%s\n\n%s %s/%s", t.Meta.Title, strings.TrimSpace(notes), checkpoint.TaskTrailer, s.Slug, t.Slug)
	var scope string
	switch {
	case all:
		if err := git.CommitAll(ctx, p.Root, message); err != nil {
			return nil, err
		}
		scope = "every change in the working tree, with the task record"
	default:
		if err := git.Commit(ctx, p.Root, message, append(paths[:len(paths):len(paths)], p.Rel(t.Path))...); err != nil {
			return nil, err
		}
		scope = "the paths you named, with the task record"
		if len(paths) == 0 {
			scope = "the task record alone, since no paths were named"
		}
	}
	fmt.Fprintln(out, "Committed: "+t.Meta.Title+" ("+scope+")")
	checkpoint.Mark(ctx, p)
	if notice := branchNotice(ctx, p); notice != "" {
		fmt.Fprintln(out, notice)
	}
	if all {
		return nil, nil
	}
	return leftovers(ctx, out, p, t, len(paths) > 0), nil
}

// openForTasks refuses to close a task of a spec that is archived, and to complete one of a draft: a draft's spec
// file is not committed yet, so its completed task would reach teammates without the spec it belongs to.
func openForTasks(s work.Spec, completing bool) error {
	switch {
	case s.Archived():
		return fmt.Errorf("spec %s is %s and archived, so its tasks are closed with it", s.Slug, s.Meta.Status)
	case completing && s.Meta.Status == work.SpecDraft:
		return fmt.Errorf("spec %s is still a draft: start it with `mem spec start %s` before completing its tasks", s.Slug, s.Slug)
	}
	return nil
}

// leftovers lists the changes a task commit left in the working tree, new files first because a forgotten new file
// is what leaves the pushed commit unable to build. named says whether the commit was limited to named paths.
func leftovers(ctx context.Context, out io.Writer, p project.Project, t work.Task, named bool) []string {
	status, err := git.Run(ctx, p.Root, "status", "--porcelain", "--untracked-files=all")
	if err != nil || status == "" {
		return nil
	}
	var added, changed []string
	for _, line := range strings.Split(status, "\n") {
		if len(line) < 4 {
			continue
		}
		if strings.HasPrefix(line, "??") {
			added = append(added, line[3:])
		} else {
			changed = append(changed, line[3:])
		}
	}
	if !named {
		fmt.Fprintln(out, "\nLeft uncommitted (no paths were named):")
	} else {
		fmt.Fprintln(out, "\nLeft uncommitted (not in the paths you named):")
	}
	for _, f := range added {
		fmt.Fprintln(out, "  new:     "+f)
	}
	for _, f := range changed {
		fmt.Fprintln(out, "  changed: "+f)
	}
	if !named {
		return []string{fmt.Sprintf("Only the task record was committed, and the working tree has uncommitted changes (listed above, new files first). If any are this task's work, commit them now as a follow-up: `git add <path>... && git commit -m \"Add the work of %s\"`; the next `mem sync` pushes it. Next time name the task's paths in `mem task complete`. Leave the others alone: another session may be working in this checkout.", t.Meta.Title)}
	}
	return []string{fmt.Sprintf("Changes outside the paths you named were left uncommitted (listed above, new files first). If any belong to this task's work, such as a new file, a generated file or one you forgot, commit them now as a follow-up: `git add <path>... && git commit -m \"Add files missed from %s\"`; the next `mem sync` pushes it. Leave the others alone: another session may be working in this checkout.", t.Meta.Title)}
}

package cli

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/output"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/work"
)

// reviewBatch is how many todos one checkpoint asks the agent to review, so a long backlog clears over a few
// checkpoints instead of taking over one session.
const reviewBatch = 5

// queue holds the records that have stood still: what onboard and the log points raise so that specs and todos do
// not pile up. Its instruction lines say what to do with each.
type queue struct {
	// finished are open specs with every task closed, assigned to the user or to nobody; finishedByOthers are
	// assigned to someone else.
	finished, finishedByOthers []work.Spec
	stalled                    []idleSpec
	drafts                     []idleSpec
	// review holds every todo due for review, longest unreviewed first.
	review []work.Todo
	now    time.Time
}

type idleSpec struct {
	spec work.Spec
	idle time.Duration
	next work.Task
}

func (q queue) empty() bool {
	return len(q.finished)+len(q.finishedByOthers)+len(q.stalled)+len(q.drafts)+len(q.review) == 0
}

// shownReview is the batch of todos to review at this checkpoint.
func (q queue) shownReview() []work.Todo {
	return q.review[:min(len(q.review), reviewBatch)]
}

// readQueue finds the records that have stood still. A folder project has todos only and runs no Git.
func readQueue(ctx context.Context, p project.Project, user string, now time.Time) (queue, error) {
	q := queue{now: now}
	todos, err := work.Todos(p)
	if err != nil {
		return q, err
	}
	for _, t := range todos {
		if t.DueForReview(now) {
			q.review = append(q.review, t)
		}
	}
	sort.SliceStable(q.review, func(i, j int) bool { return q.review[i].LastReviewed().Before(q.review[j].LastReviewed()) })
	if p.Folder() {
		return q, nil
	}
	specs, err := work.Specs(p, false)
	if err != nil {
		return q, err
	}
	for _, s := range specs {
		tasks, err := work.Tasks(s)
		if err != nil {
			return q, err
		}
		pending := work.PendingTasks(tasks)
		if len(tasks) > 0 && len(pending) == 0 {
			if s.Meta.AssignedTo == "" || s.Meta.AssignedTo == user {
				q.finished = append(q.finished, s)
			} else {
				q.finishedByOthers = append(q.finishedByOthers, s)
			}
			continue
		}
		idle := now.Sub(lastChange(ctx, p, s, now))
		if idle <= work.StaleAfter {
			continue
		}
		item := idleSpec{spec: s, idle: idle}
		if len(pending) > 0 {
			item.next = pending[0]
		}
		switch s.Meta.Status {
		case work.SpecActive:
			if len(pending) > 0 {
				q.stalled = append(q.stalled, item)
			}
		case work.SpecDraft:
			q.drafts = append(q.drafts, item)
		}
	}
	return q, nil
}

// lastChange is when the spec's directory was last committed, or its creation time when it never was.
func lastChange(ctx context.Context, p project.Project, s work.Spec, now time.Time) time.Time {
	last, err := git.Run(ctx, p.Root, "log", "-1", "--format=%ct", "--", p.Rel(s.Dir))
	if unix, convErr := strconv.ParseInt(last, 10, 64); err == nil && convErr == nil {
		return time.Unix(unix, 0)
	}
	if created, err := time.Parse(time.RFC3339, s.Meta.Created); err == nil {
		return created
	}
	return now
}

// writeQueue renders the 🧹 QUEUE section and reports whether there was anything to show.
func writeQueue(out io.Writer, q queue) bool {
	if q.empty() {
		return false
	}
	output.Section(out, "🧹 QUEUE")
	group := func(heading string, lines []string) {
		if len(lines) == 0 {
			return
		}
		fmt.Fprintln(out, heading)
		for _, line := range lines {
			fmt.Fprintln(out, "- "+line)
		}
		fmt.Fprintln(out)
	}
	var lines []string
	for _, s := range q.finished {
		lines = append(lines, fmt.Sprintf("%s (%s), tasks %s", s.Meta.Title, s.Slug, taskProgress(s)))
	}
	group("Finished specs: every task is closed, but the spec is still open.", lines)
	lines = nil
	for _, s := range q.finishedByOthers {
		lines = append(lines, fmt.Sprintf("%s (%s), tasks %s, assigned to %s", s.Meta.Title, s.Slug, taskProgress(s), s.Meta.AssignedTo))
	}
	group("Finished specs assigned to others:", lines)
	lines = nil
	for _, i := range q.stalled {
		lines = append(lines, fmt.Sprintf("%s (%s, %s), tasks %s, unchanged for %s; next task: %s (%s)", i.spec.Meta.Title, i.spec.Slug, orDash(i.spec.Meta.AssignedTo), taskProgress(i.spec), days(i.idle), i.next.Meta.Title, i.next.Slug))
	}
	group(fmt.Sprintf("Stalled specs: active, with no change for over %s.", days(work.StaleAfter)), lines)
	lines = nil
	for _, i := range q.drafts {
		lines = append(lines, fmt.Sprintf("%s (%s), unchanged for %s", i.spec.Meta.Title, i.spec.Slug, days(i.idle)))
	}
	group(fmt.Sprintf("Drafts not started: no change for over %s.", days(work.StaleAfter)), lines)
	lines = nil
	for _, t := range q.shownReview() {
		lines = append(lines, fmt.Sprintf("%s (%s, %s), last reviewed %s ago", t.Meta.Title, t.Slug, t.PriorityLabel(q.now), days(q.now.Sub(t.LastReviewed()))))
	}
	heading := fmt.Sprintf("Todos due for review: not reviewed for over %s.", days(work.StaleAfter))
	if more := len(q.review) - len(lines); more > 0 {
		heading = fmt.Sprintf("Todos due for review: %d not reviewed for over %s; these are the %d waiting longest, and the other %d come up at later checkpoints.", len(q.review), days(work.StaleAfter), len(lines), more)
	}
	group(heading, lines)
	return true
}

// queueSteps are the instruction lines for the queue, in the order they should be taken up.
func queueSteps(q queue, folder bool) []string {
	var steps []string
	if len(q.finished) > 0 {
		steps = append(steps, fmt.Sprintf("Complete the finished specs under 🧹 QUEUE now, without asking first: for each of %s, check every Success Criterion against the code and run `mem spec complete <spec>`, then tell the user which specs you completed. If a criterion does not hold, tell the user instead of completing that spec.", specNames(q.finished)))
	}
	if len(q.finishedByOthers) > 0 {
		steps = append(steps, fmt.Sprintf("Tell the user that %s look finished and that whoever they are assigned to should complete them.", specNames(q.finishedByOthers)))
	}
	if len(q.stalled) > 0 {
		steps = append(steps, "Put each stalled spec under 🧹 QUEUE to the user with its next task, and record what they decide: do the task now; it is already done (`mem task complete <task> \"<what the user confirmed>\" --spec <spec>`); it will not be done (`mem task drop <task> \"<reason>\" --spec <spec>`); or abandon the spec (`mem spec abandon <spec> --reason \"<why>\"`).")
	}
	if len(q.drafts) > 0 {
		steps = append(steps, "Ask the user about each draft under 🧹 QUEUE: start it (`mem spec start <spec>`) or abandon it (`mem spec abandon <spec> --reason \"<why>\"`).")
	}
	if len(q.review) > 0 {
		step := "Review the todos due for review under 🧹 QUEUE against the code and the project's state: delete those that are done (`mem todo delete <todo>`) and tell the user; ask the user about those that look obsolete or need a judgement; confirm those still needed with `mem todo priority <todo> <priority>`, choosing the priority again, which marks them reviewed."
		if !folder {
			step += " Commit the changed todo files with your next commit or log."
		}
		steps = append(steps, step)
	}
	return steps
}

func specNames(specs []work.Spec) string {
	names := make([]string, len(specs))
	for i, s := range specs {
		names[i] = fmt.Sprintf("%s (%s)", s.Meta.Title, s.Slug)
	}
	return strings.Join(names, ", ")
}

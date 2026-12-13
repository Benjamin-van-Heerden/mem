package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Benjamin-van-Heerden/mem/internal/converge"
	"github.com/Benjamin-van-Heerden/mem/internal/hooks"
	"github.com/Benjamin-van-Heerden/mem/internal/output"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/release"
	"github.com/Benjamin-van-Heerden/mem/internal/servers"
	"github.com/Benjamin-van-Heerden/mem/internal/structure"
	"github.com/spf13/cobra"
)

// A context longer than inlineContextLimit bytes goes to a file, and past readInPartsBytes onboard says how to read a
// file that size: Claude Code's reader refuses one of roughly 65,000 bytes.
const (
	inlineContextLimit = 14000
	readInPartsBytes   = 50000
)

func (a *app) onboardCommand() *cobra.Command {
	var offline bool
	cmd := &cobra.Command{
		Use:   "onboard",
		Short: "Sync with the shared codebase, apply updates and build project context",
		Long:  "Run it at the start of every session. It updates mem itself when a newer release exists, leaves staging or production for the development branch, brings the branch up to date, applies mem's updates to the project's files and commits them, syncs template items, and prints the project context: the structure doc, docs, runnable output, specs, todos, recent work logs and the instruction for the agent. A context too long to print is written to .mem/local/onboard.md. --offline uses no network: nothing is updated, fetched or pushed.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			var updateLine string
			if !offline {
				var takeOver bool
				if updateLine, takeOver = autoUpdate(ctx); takeOver {
					fmt.Fprintln(cmd.OutOrStdout(), updateLine)
					rerun(cmd.OutOrStdout())
				}
			}
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			if p.Folder() {
				return a.onboardFolder(cmd, p, updateLine)
			}
			user, err := a.user(cmd, p)
			if err != nil {
				return err
			}
			before := readKnowledge(p)
			branchLines, stuck := leaveGuardedBranch(ctx, p, offline)
			if branchLines != nil && !stuck {
				// Development may hold a different config than the branch the checkout was on.
				if p, err = a.project(cmd); err != nil {
					return err
				}
			}
			report := converge.Local(ctx, p)
			if !offline && !stuck {
				report = converge.Sync(ctx, p)
				if p, err = a.project(cmd); err != nil {
					return err
				}
				deletedLines, switched, deletedStuck := leaveDeletedBranch(ctx, p, report)
				branchLines, stuck = append(branchLines, deletedLines...), deletedStuck
				if switched {
					// The new development branch holds the config that names it, and may be behind its remote copy.
					if p, err = a.project(cmd); err != nil {
						return err
					}
					report = converge.Sync(ctx, p)
					if p, err = a.project(cmd); err != nil {
						return err
					}
				}
			}
			var updates, templateLines []string
			if stuck {
				// Still on staging or production, or on a development branch deleted from the remote: no commits, so
				// nothing lands there. The guards still go in.
				if updates, err = hooks.Sync(ctx, p); err != nil {
					return err
				}
			} else {
				if updates, err = applyUpdates(ctx, &p, !offline); err != nil {
					return err
				}
				if templateLines, err = syncTemplates(ctx, &p, !offline); err != nil {
					return err
				}
			}
			updates = append(branchLines, updates...)
			if updateLine != "" {
				updates = append([]string{updateLine}, updates...)
			}
			agents, err := readAgents(p)
			if err != nil {
				return err
			}
			if warning := agentsSizeWarning(agents, p.Folder()); warning != "" {
				updates = append(updates, warning)
			}
			report = afterUpdates(ctx, p, report)
			if line := converge.Worktree(report); line != "" {
				report.Nudges = append([]string{line}, report.Nudges...)
			}

			var buf bytes.Buffer
			knowledgeChanged := renderKnowledgeChanges(&buf, before, readKnowledge(p))
			state, err := writeContext(ctx, &buf, p, user)
			if err != nil {
				return err
			}
			state.knowledgeChanged = knowledgeChanged

			out := cmd.OutOrStdout()
			output.Heading(out, "📄 MEM ONBOARD: "+p.Config.Name)
			if p.Config.Description != "" {
				fmt.Fprintln(out, p.Config.Description)
			}
			fmt.Fprintf(out, "Developer: %s\n", user)
			renderReport(out, report, offline)
			line, baseMissing := baseLine(ctx, p, report.Branch)
			if line != "" {
				fmt.Fprintln(out, line)
			}
			if !p.Config.Git.SingleBranch {
				renderReleases(out, p, release.CurrentStatus(ctx, p))
			}
			if len(updates) > 0 {
				output.Section(out, "🔄 UPDATES")
				for _, line := range updates {
					fmt.Fprintln(out, line)
				}
			}
			if len(templateLines) > 0 {
				output.Section(out, "🧩 TEMPLATES")
				for _, line := range templateLines {
					fmt.Fprintln(out, line)
				}
			}
			if err := emitContext(out, &buf, p); err != nil {
				return err
			}
			state.baseMissing = baseMissing
			state.updateWarnings = hasWarning(updates)
			state.templateWarnings = hasWarning(templateLines)
			state.templateTodos = hasTemplateTodo(templateLines)
			renderOnboardInstruction(out, report, state)
			return nil
		},
	}
	cmd.Flags().BoolVar(&offline, "offline", false, "Skip fetching and syncing with the remote")
	return cmd
}

// emitContext prints the context, or writes it to a file and points the agent there when it is too long to print.
func emitContext(out io.Writer, buf *bytes.Buffer, p project.Project) error {
	if buf.Len() <= inlineContextLimit {
		_, err := out.Write(buf.Bytes())
		return err
	}
	output.Section(buf, "🏷️ SESSION TITLE")
	fmt.Fprintln(buf, sessionTitleReminder())
	path := p.Path("local", "onboard.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return err
	}
	output.Section(out, "📚 PROJECT CONTEXT")
	fmt.Fprintf(out, "The project context is %d lines long and was written to %s.\n", bytes.Count(buf.Bytes(), []byte("\n")), p.Rel(path))
	fmt.Fprintln(out, "You must read that file in full, every line, before doing anything else. A partial read is not enough.")
	if buf.Len() > readInPartsBytes {
		fmt.Fprintf(out, "It is about %s, which some file tools refuse to read at once. If yours does, read it in parts of a few hundred lines, one after the other, up to its last line.\n", kb(buf.Len()))
	}
	return nil
}

func renderReport(out io.Writer, r converge.Report, offline bool) {
	output.Section(out, "🌿 SHARED CODEBASE")
	switch {
	case offline:
		fmt.Fprintln(out, "Remote: not fetched (--offline)")
	case r.Fetched:
		fmt.Fprintf(out, "Remote: fetched from %s\n", r.Remote)
	}
	branch := r.Branch
	if branch == "" {
		branch = "(detached HEAD)"
	}
	fmt.Fprintf(out, "Branch: %s", branch)
	if r.Upstream != "" {
		fmt.Fprintf(out, " (tracking %s: %d ahead, %d behind)", r.Upstream, r.Ahead, r.Behind)
	}
	fmt.Fprintln(out)
	if r.Dirty || r.Untracked {
		fmt.Fprintln(out, "Uncommitted changes: yes")
	} else {
		fmt.Fprintln(out, "Uncommitted changes: no")
	}
	for _, line := range r.Done {
		fmt.Fprintln(out, "✔ "+line)
	}
	for _, line := range r.Nudges {
		fmt.Fprintln(out, "⚠️ "+line)
	}
}

type contextState struct {
	// active holds the slugs of the user's active specs.
	active           []string
	drift            structure.Drift
	updateWarnings   bool
	templateWarnings bool
	templateTodos    bool
	// critical names the open critical todos, which the agent takes up right after onboard.
	critical         []string
	knowledgeChanged bool
	stale            bool
	queue            queue
	// servers are the dev servers listed under 🖥️ DEV SERVERS.
	servers     []servers.Server
	setup       setupState
	baseMissing int
	// longStructure and longDocs are the sizes of the structure doc and the docs when onboard flagged them as long.
	longStructure int
	longDocs      int
}

func renderReleases(out io.Writer, p project.Project, st release.Status) {
	g := p.Config.Git
	output.Section(out, "🚀 RELEASES")
	if len(st.Missing) > 0 {
		fmt.Fprintf(out, "Not on %s yet: %s. The first `mem promote staging` creates %s and `mem promote production` creates %s.\n", g.Remote, strings.Join(st.Missing, ", "), g.Staging, g.Production)
		return
	}
	switch {
	case st.Tag != "":
		fmt.Fprintf(out, "Production (%s): %s, released %s\n", g.Production, st.Tag, st.TagAge)
	default:
		fmt.Fprintf(out, "Production (%s): no release tag yet\n", g.Production)
	}
	fmt.Fprintf(out, "Staging (%s): %d commit(s) ahead of production\n", g.Staging, st.StagingAhead)
	fmt.Fprintf(out, "Development (%s): %d commit(s) ahead of staging", g.Development, st.DevAhead)
	if st.OldestUnreleased != "" {
		fmt.Fprintf(out, ", the oldest from %s", st.OldestUnreleased)
	}
	fmt.Fprintln(out)
	for _, b := range []struct {
		name    string
		outside int
	}{{g.Staging, st.StagingOutside}, {g.Production, st.ProductionOutside}} {
		if b.outside > 0 {
			fmt.Fprintf(out, "⚠️ %s/%s has %d commit(s) that are not on %s, so promotion cannot fast-forward it. Tell the user; bring them into %s with `git merge --no-ff --no-edit %s/%s` on %s, then run `mem sync`.\n", g.Remote, b.name, b.outside, g.Development, g.Development, g.Remote, b.name, g.Development)
		}
	}
}

func renderOnboardInstruction(out io.Writer, r converge.Report, state contextState) {
	lines := []string{"Your next response must:"}
	step := func(text string) { lines = append(lines, fmt.Sprintf("%d. %s", len(lines), text)) }
	if state.knowledgeChanged {
		step("Follow the memories under 🧠 CHANGED MEMORIES for the rest of this session, and use the skills under 🛠️ CHANGED SKILLS where they apply: they changed after this session started.")
	}
	if len(r.Nudges) > 0 {
		step("Tell the user about each ⚠️ item under 🌿 SHARED CODEBASE.")
	}
	if state.baseMissing > 0 {
		step("Mention the released commits not merged in yet, under Base in 🌿 SHARED CODEBASE. Merge them only when the user asks, as described there.")
	}
	if state.updateWarnings {
		step("Tell the user about each ⚠️ item under 🔄 UPDATES and settle it with them.")
	}
	if state.templateWarnings {
		step("Tell the user about each ⚠️ item under 🧩 TEMPLATES and settle it with them.")
	}
	if state.templateTodos {
		step(templateTodoInstruction(state.setup.present))
	}
	if len(state.critical) > 0 {
		step(criticalTodoInstruction(state.critical))
	}
	if state.setup.present {
		step(setupInstruction(state.setup))
		if !state.setup.finished() {
			output.Instruction(out, lines...)
			return
		}
	}
	for _, line := range onboardQueueSteps(state.queue, false) {
		step(line)
	}
	for _, line := range serverSteps(state.servers) {
		step(line)
	}
	switch len(state.active) {
	case 0:
	case 1:
		step(fmt.Sprintf("Summarize where your active spec %s stands and name its next pending task.", state.active[0]))
	default:
		step(fmt.Sprintf("Summarize where each of your active specs (%s) stands and name its next pending task.", strings.Join(state.active, ", ")))
	}
	switch {
	case state.drift.Missing:
		step("Mention that there is no codebase structure doc yet, and offer to create one with `mem structure`.")
	case state.drift.Stale():
		step("Mention that the codebase structure doc is out of date, and offer to refresh it with `mem structure`.")
	}
	for _, line := range longDocSteps(state) {
		step(line)
	}
	if state.stale {
		step("Go through each branch under ⏳ CHECK THESE with the user: it has probably been forgotten. Merge, delete or keep each as they decide.")
	}
	sources := "the open specs, open todos and release status"
	if r.SingleBranch {
		sources = "the open specs and open todos"
	}
	step("Summarize the project state from " + sources + ". Use tables where they help. Work logs are background: do not present what an old log planned as open work unless a spec or todo still holds it.")
	step("Ask the user how they would like to proceed.")
	lines = append(lines, "", "If the user has already said what to work on, confirm it briefly and continue with that instead of asking.", nameSession())
	output.Instruction(out, lines...)
}

// longDocSteps raise the documents onboard flagged as long: every session pays for them, so the user decides.
func longDocSteps(state contextState) []string {
	var steps []string
	if state.longStructure > 0 {
		steps = append(steps, fmt.Sprintf("Mention that the structure doc has grown to about %s, which every session reads in full, and offer to condense it to a map.", kb(state.longStructure)))
	}
	if state.longDocs > 0 {
		steps = append(steps, fmt.Sprintf("Tell the user that the project docs take about %s of every session's context, and offer to shorten them or to move guides that matter only for some tasks into skills.", kb(state.longDocs)))
	}
	return steps
}

// onboardQueueSteps are the queue's steps at onboard: finished specs are bookkeeping and are completed whatever the
// user has asked for; the rest is raised in the response, and the todo review comes before new work.
func onboardQueueSteps(q queue, folder bool) []string {
	steps := queueSteps(q, folder)
	if len(q.finished) > 0 {
		steps[0] += " Do this even when the user has already named other work: it is bookkeeping."
	}
	if len(q.review) > 0 {
		steps[len(steps)-1] += " Do the review before taking up new work, unless the user decides otherwise."
	}
	return steps
}

// criticalTodoInstruction puts the critical todos ahead of other work, also when the user has already named some.
func criticalTodoInstruction(critical []string) string {
	return fmt.Sprintf("Critical todos are open: %s. Raise them with the user first, even when they have already named other work, and take them up before anything else unless the user decides otherwise.", strings.Join(critical, "; "))
}

func driftNudges(ctx context.Context, out io.Writer, p project.Project) {
	r := converge.Local(ctx, p)
	if len(r.Nudges) == 0 {
		return
	}
	output.Section(out, "🌿 SHARED CODEBASE")
	for _, line := range r.Nudges {
		fmt.Fprintln(out, "⚠️ "+line)
	}
}

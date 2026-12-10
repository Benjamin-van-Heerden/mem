package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/Benjamin-van-Heerden/mem/internal/agentsmd"
	"github.com/Benjamin-van-Heerden/mem/internal/buildinfo"
	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/hooks"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/spf13/cobra"
)

type app struct {
	dir string
}

func New() *cobra.Command {
	a := &app{}
	root := &cobra.Command{
		Use:               "mem",
		Short:             "Context building and work records for coding agents",
		SilenceUsage:      true,
		SilenceErrors:     true,
		PersistentPreRunE: a.refuseInFolder,
	}
	root.PersistentFlags().StringVar(&a.dir, "dir", ".", "Run against the repository containing this directory")
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(
		versionCommand(),
		updateCommand(),
		a.initCommand(),
		a.memoryCommand(),
		a.specCommand(),
		a.taskCommand(),
		a.todoCommand(),
		a.logCommand(),
		a.onboardCommand(),
		a.syncCommand(),
		a.structureCommand(),
		a.checkCommand(),
		a.promoteCommand(),
		a.deployCommand(),
		a.templateCommand(),
		a.hookCommand(),
		a.importCommand(),
		a.serversCommand(),
	)
	return root
}

// notInFolder lists the commands a folder project has no use for, whole groups by their first word.
var notInFolder = map[string]bool{
	"sync": true, "check": true, "promote": true, "deploy": true, "import": true, "template": true, "spec": true, "task": true, "servers": true,
	"log commit": true, "hook pre-push": true, "hook pre-commit": true, "hook post-commit": true,
}

func (a *app) refuseInFolder(cmd *cobra.Command, args []string) error {
	path := strings.TrimPrefix(cmd.CommandPath(), "mem ")
	group, _, _ := strings.Cut(path, " ")
	if !notInFolder[path] && !notInFolder[group] {
		return nil
	}
	if p, err := a.project(cmd); err == nil && p.Folder() {
		return project.ErrFolder
	}
	return nil
}

// instructionKind picks the managed instructions for a project.
func instructionKind(c project.Config) agentsmd.Kind {
	switch {
	case c.Folder():
		return agentsmd.Folder
	case c.Git.SingleBranch:
		return agentsmd.SingleBranch
	}
	return agentsmd.Staged
}

func (a *app) project(cmd *cobra.Command) (project.Project, error) {
	return project.Load(cmd.Context(), a.dir)
}

func (a *app) user(cmd *cobra.Command, p project.Project) (string, error) {
	return project.User(cmd.Context(), p)
}

// commitBranch refuses a command that commits while the checkout is on a branch commits are never made on: staging,
// production or a single-branch project's base. The Git hooks refuse such a commit too, but only where they are
// installed and find mem; mem's own commands hold to the rule without them, and before they change any record.
func commitBranch(ctx context.Context, p project.Project) error {
	if p.Folder() {
		return nil
	}
	if err := hooks.PreCommit(ctx, p); err != nil {
		return fmt.Errorf("%v, then run this command again", err)
	}
	return nil
}

// publish commits and pushes mem-owned paths so teammates see the change, and describes the outcome.
func publish(ctx context.Context, p project.Project, online bool, message string, paths ...string) string {
	if err := hooks.PreCommit(ctx, p); err != nil {
		return fmt.Sprintf("⚠️ Saved locally but not committed: %v. Tell the user; commit %s there.", err, strings.Join(paths, ", "))
	}
	if !online {
		// Offline, as `mem onboard --offline` asks: the commit waits for the next sync to push it.
		if err := git.Commit(ctx, p.Root, message, paths...); err != nil {
			return fmt.Sprintf("⚠️ Saved locally but could not commit (%v). Tell the user; commit %s together with the next commit.", err, strings.Join(paths, ", "))
		}
		return "Committed: " + message + " (not pushed, since this run is offline: the next `mem sync` pushes it)"
	}
	pushed, err := git.CommitPaths(ctx, p.Root, p.Config.Git.Remote, message, paths...)
	var line string
	switch {
	case errors.Is(err, git.ErrPush):
		line = fmt.Sprintf("⚠️ Committed %q, but the push failed (%v). Run `mem sync`, which brings in what others pushed and pushes this; tell the user if it still fails.", message, err)
	case err != nil:
		return fmt.Sprintf("⚠️ Saved locally but could not commit (%v). Tell the user; commit %s together with the next commit.", err, strings.Join(paths, ", "))
	case pushed:
		line = "Committed and pushed: " + message
	default:
		line = "Committed: " + message + " (this branch has no upstream, so nothing was pushed)"
	}
	if notice := branchNotice(ctx, p); notice != "" {
		line += "\n" + notice
	}
	return line
}

// branchNotice says, on a branch other than development, that a record committed there reaches teammates only
// when the branch merges. Records stay on the branch they are changed on; mem never commits them elsewhere.
func branchNotice(ctx context.Context, p project.Project) string {
	branch, dev := git.CurrentBranch(ctx, p.Root), p.Config.Git.Development
	if branch == "" || branch == dev {
		return ""
	}
	return fmt.Sprintf("You are on %s, not %s: teammates see this record change once %s merges into %s.", branch, dev, branch, dev)
}

func table(w io.Writer, rows [][]string) {
	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	for _, row := range rows {
		for i, cell := range row {
			if i > 0 {
				fmt.Fprint(tw, "\t")
			}
			fmt.Fprint(tw, cell)
		}
		fmt.Fprintln(tw)
	}
	tw.Flush()
}

func readAgents(p project.Project) (string, error) {
	data, err := os.ReadFile(filepath.Join(p.Root, "AGENTS.md"))
	return string(data), err
}

func writeAgents(p project.Project, text string) error {
	return os.WriteFile(filepath.Join(p.Root, "AGENTS.md"), []byte(text), 0o644)
}

func versionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the mem version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "mem %s (%s, schema %d)\n", buildinfo.Version, buildinfo.Commit, project.Schema)
		},
	}
}

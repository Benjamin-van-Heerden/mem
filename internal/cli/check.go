package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/output"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/shell"
	"github.com/spf13/cobra"
)

func (a *app) checkCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Run the project's checks, such as its linter and tests",
		Long:  "Runs each command in [checks] commands of .mem/config.toml from the repository root, in order, and stops at the first failure. `mem promote staging` and `mem deploy` run the same checks and refuse when they fail. Since the checks run on this checkout, both also refuse unless it holds the commit being promoted with nothing uncommitted. In a single-branch project, which has no promotion, `mem task complete` and `mem spec complete` do.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(p.Config.Checks.Commands) == 0 {
				output.Section(out, "✅ CHECKS")
				fmt.Fprintln(out, "No checks are set for this project.")
				if warning := unknownSettings(p); warning != "" {
					fmt.Fprintln(out, warning)
				}
				output.Instruction(out,
					"Add the project's linter, type checker and tests to .mem/config.toml, then run `mem check` again:",
					"",
					"[checks]",
					"commands = ['<lint command>', '<test command>']",
				)
				return nil
			}
			return runChecks(cmd.Context(), out, p, "run `mem check` again")
		},
	}
}

// checksCover refuses a promotion whose checks would not test what is promoted. The checks run on the files of this
// checkout, so it must hold exactly the commit being promoted (commit, or any commit when it is "") with nothing
// uncommitted: otherwise a stale checkout passes them for a teammate's broken commit, or a file that was never
// committed makes them pass. fix says how to bring the checkout to the commit. A project without checks passes.
func checksCover(ctx context.Context, p project.Project, commit, fix string) error {
	if len(p.Config.Checks.Commands) == 0 {
		return nil
	}
	head, err := git.Run(ctx, p.Root, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if commit != "" && head != commit {
		return fmt.Errorf("the checks run on this checkout, which is at %s, not at %s, the commit to promote, so passing them would say nothing about it. %s", shortCommit(head), shortCommit(commit), fix)
	}
	status, err := git.Run(ctx, p.Root, "status", "--porcelain")
	if err != nil {
		return err
	}
	if status == "" {
		return nil
	}
	var files []string
	for _, line := range strings.Split(status, "\n") {
		if len(line) > 3 {
			files = append(files, line[3:])
		}
	}
	if len(files) > 5 {
		files = append(files[:5], fmt.Sprintf("and %d more", len(files)-5))
	}
	return fmt.Errorf("the checks run on this checkout, and it has uncommitted changes (%s), so passing them would say nothing about the commit to promote. Tell the user. Commit what is finished and run `mem sync`, or set your own unfinished changes aside with `git stash --include-untracked`; if they are another session's work, promote once that session has committed", strings.Join(files, ", "))
}

func shortCommit(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// unknownSettings is the warning for settings in .mem/config.toml that mem does not read, or "".
func unknownSettings(p project.Project) string {
	keys := project.UnknownSettings(p.Root)
	if len(keys) == 0 {
		return ""
	}
	return fmt.Sprintf("⚠️ .mem/config.toml has settings mem does not know: %s. They have no effect, and mem leaves them out the next time it writes the file. Tell the user; check each for a misspelt table or key against .mem/README.md.", strings.Join(keys, ", "))
}

// runChecks runs the project's checks and prints a line for each; retry says what to run again once a failure is fixed.
// A project without any passes.
func runChecks(ctx context.Context, out io.Writer, p project.Project, retry string) error {
	// A misspelt [checks] table would otherwise let a promotion through unchecked.
	if warning := unknownSettings(p); warning != "" {
		fmt.Fprintln(out, warning)
	}
	commands := p.Config.Checks.Commands
	if len(commands) == 0 {
		return nil
	}
	output.Section(out, "✅ CHECKS")
	for _, command := range commands {
		start := time.Now()
		cmd := shell.Command(ctx, command)
		cmd.Dir = p.Root
		result, err := cmd.CombinedOutput()
		elapsed := time.Since(start).Round(100 * time.Millisecond)
		if err != nil {
			fmt.Fprintf(out, "✘ %s (%s)\n\n%s\n", command, elapsed, result)
			output.Instruction(out, fmt.Sprintf("Fix what failed, then %s. `mem check` runs the checks on their own.", retry))
			return fmt.Errorf("checks failed: %s", command)
		}
		fmt.Fprintf(out, "✔ %s (%s)\n", command, elapsed)
	}
	return nil
}

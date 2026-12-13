package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Benjamin-van-Heerden/mem/internal/agenthooks"
	"github.com/Benjamin-van-Heerden/mem/internal/agentsmd"
	"github.com/Benjamin-van-Heerden/mem/internal/buildinfo"
	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/hooks"
	"github.com/Benjamin-van-Heerden/mem/internal/output"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/release"
	"github.com/Benjamin-van-Heerden/mem/internal/templates"
	"github.com/spf13/cobra"
)

const localIgnore = "/.mem/local/"

func (a *app) initCommand() *cobra.Command {
	config := project.Config{Schema: project.Schema}
	var templateNames []string
	var templateSource string
	var noTemplate, folder bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Set up mem in the current Git repository, or with --folder in a plain folder",
		Long:  "Without --template or --no-template it changes nothing and lists the template library's templates, for the user to choose from. With one of them it writes .mem/config.toml, the guides in .mem/, the mem block in AGENTS.md (existing content is kept), the agent hook files and the .gitignore entry, creates the development, staging and production branches that are missing, and commits and pushes the setup on the development branch. --single-branch sets up a project without release branches, and --folder a plain folder without Git. It refuses a repository that already has .mem/config.toml, and checks what could refuse the project before it creates a branch.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if folder {
				return a.initFolder(cmd, config.Name, config.Description)
			}
			root, err := git.Toplevel(cmd.Context(), a.dir)
			if err != nil {
				return fmt.Errorf("%w; run `mem init --folder` to set up a plain folder without Git", err)
			}
			if _, err := os.Stat(project.ConfigPath(root)); err == nil {
				return errors.New("this repository already has .mem/config.toml")
			}
			if err := agentsIsAFile(root); err != nil {
				return err
			}
			if config.Name == "" {
				config.Name = filepath.Base(root)
			}
			if len(templateNames) > 0 && noTemplate {
				return errors.New("--template and --no-template exclude each other")
			}
			if config.Git.SingleBranch {
				if err := singleBranchConfig(cmd, root, &config); err != nil {
					return err
				}
			}
			var lib templates.Library
			var libWarning string
			if len(templateNames) == 0 && !noTemplate {
				return askForTemplates(cmd.Context(), cmd.OutOrStdout(), librarySource(templateSource, ""))
			}
			if len(templateNames) > 0 {
				config.Templates.Source = librarySource(templateSource, "")
				if lib, libWarning, err = templates.Open(cmd.Context(), config.Templates.Source, true); err != nil {
					return err
				}
				config.Templates.Use = templateNames
				if _, _, err := lib.Items(templateNames); err != nil {
					return err
				}
			}
			// What can refuse the project is checked before a branch is created or pushed. The files are read again
			// once the checkout is on the development branch, which may hold other versions of them.
			if current, err := os.ReadFile(filepath.Join(root, "AGENTS.md")); err == nil {
				if _, err := agentsmd.Install(string(current), buildinfo.Version, instructionKind(config)); err != nil {
					return fmt.Errorf("%w. Fix AGENTS.md, then run `mem init` again; nothing was changed", err)
				}
			}
			if err := agenthooks.Check(root); err != nil {
				return fmt.Errorf("%w. Fix the file, then run `mem init` again; nothing was changed", err)
			}
			ensure := ensureBranches
			if config.Git.SingleBranch {
				ensure = ensureSingleBranch
			}
			branchLines, err := ensure(cmd.Context(), root, config.Git)
			if err != nil {
				return err
			}
			editedBefore := uncommittedFiles(cmd.Context(), root)
			claudeTracked := tracked(cmd.Context(), root, "CLAUDE.md")
			agentsPath := filepath.Join(root, "AGENTS.md")
			existing, err := os.ReadFile(agentsPath)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			agents, err := agentsmd.Install(string(existing), buildinfo.Version, instructionKind(config))
			if err != nil {
				return err
			}
			if err := project.WriteConfig(root, config); err != nil {
				return err
			}
			if err := os.WriteFile(agentsPath, []byte(agents), 0o644); err != nil {
				return err
			}
			if err := agentsmd.WriteGuides(root); err != nil {
				return err
			}
			if _, err := ensureIgnored(root, localIgnore); err != nil {
				return err
			}
			if _, err := agenthooks.SyncClaude(root, agenthooks.ClaudeHooks{Compact: true, Prompt: true}); err != nil {
				return err
			}
			if _, err := agenthooks.SyncCursor(root, true); err != nil {
				return err
			}
			if _, err := agenthooks.SyncCodex(root, agenthooks.CodexHooks{Compact: true, Prompt: true}); err != nil {
				return err
			}
			removed, err := removeClaudeLink(root)
			if err != nil {
				return err
			}
			p := project.Project{Root: root, Config: config}
			hookLines, err := hooks.Sync(cmd.Context(), p)
			if err != nil {
				return err
			}
			var synced templates.Result
			var setup string
			if len(templateNames) > 0 {
				if synced, err = templates.Sync(&p, lib, templateNames...); err != nil {
					return err
				}
				if setup, err = lib.Setup(templateNames); err != nil {
					return err
				}
			}
			if setup != "" {
				if err := os.WriteFile(filepath.Join(root, templates.SetupPath), []byte(setup), 0o644); err != nil {
					return err
				}
				synced.Paths = append(synced.Paths, templates.SetupPath)
			}
			written := []string{p.Rel(project.ConfigPath(root)), "AGENTS.md", ".gitignore", agenthooks.ClaudeSettingsPath, agenthooks.CursorHooksPath, agenthooks.CodexHooksPath}
			for _, g := range agentsmd.Guides {
				written = append(written, g.Path)
			}
			if removed && claudeTracked {
				written = append(written, "CLAUDE.md")
			}
			commitLines, uncommitted := commitSetup(cmd.Context(), p, append(written, synced.Paths...), editedBefore)

			out := cmd.OutOrStdout()
			output.Heading(out, "📦 MEM INITIALIZED")
			fmt.Fprintf(out, "Project: %s\n", config.Name)
			if config.Git.SingleBranch {
				fmt.Fprintf(out, "Branches: %s (single branch; remote %s)\n", config.Git.Development, config.Git.Remote)
			} else {
				fmt.Fprintf(out, "Branches: %s → %s → %s (remote %s)\n", config.Git.Development, config.Git.Staging, config.Git.Production, config.Git.Remote)
			}
			output.Section(out, "📄 FILES")
			fmt.Fprintln(out, ".mem/config.toml   project configuration")
			fmt.Fprintln(out, agentsmd.InstallGuide.Path+"    how to install mem, for teammates and agents without it")
			fmt.Fprintln(out, agentsmd.Readme.Path+"     how mem works: its files, configuration, runnables, records and hooks")
			fmt.Fprintln(out, "AGENTS.md           mem instructions and project memories added; existing content kept")
			fmt.Fprintln(out, ".gitignore          ignores .mem/local/")
			fmt.Fprintln(out, agenthooks.ClaudeSettingsPath+"  Claude Code hook that runs `mem hook compact` after compaction")
			fmt.Fprintln(out, agenthooks.CursorHooksPath+"     Cursor hook that has the agent write a due work log when a turn ends")
			fmt.Fprintln(out, agenthooks.CodexHooksPath+"      "+codexHooksSummary)
			for _, line := range hookLines {
				fmt.Fprintln(out, line)
			}
			if removed {
				fmt.Fprintln(out, claudeLinkRemoved)
			}
			if settingsIgnored(cmd.Context(), root, agenthooks.ClaudeSettingsPath) {
				fmt.Fprintln(out, sharedSettingsWarning)
			}
			for _, line := range ignoredRecords(cmd.Context(), root) {
				fmt.Fprintln(out, line)
			}
			if setup != "" {
				fmt.Fprintln(out, templates.SetupPath+"      one-time setup from the template; onboard walks through it until the file is deleted")
			}
			if len(templateNames) > 0 {
				output.Section(out, "🧩 TEMPLATES: "+strings.Join(templateNames, ", "))
				fmt.Fprintf(out, "Library: %s\n", config.Templates.Source)
				renderTemplateSync(out, libWarning, synced)
			}
			output.Section(out, "🌿 BRANCHES")
			for _, line := range append(branchLines, commitLines...) {
				fmt.Fprintln(out, line)
			}
			steps := []string{"Read AGENTS.md now: it contains the working instructions for this project."}
			if len(uncommitted) > 0 {
				dev := config.Git.Development
				steps = append(steps, fmt.Sprintf("Tell the user what init left uncommitted (%s). Commit it on %s, together with any edits it already had, and push %s so every clone shares the setup.", strings.Join(describePaths(uncommitted), ", "), dev, dev))
			}
			if setup != "" {
				steps = append(steps, "Run `mem onboard`: it builds the project context and presents the template's setup, which comes before any other work.")
			} else {
				steps = append(steps, "Run `mem onboard` to build the project context.")
			}
			for i := range steps {
				steps[i] = fmt.Sprintf("%d. %s", i+1, steps[i])
			}
			output.Instruction(out, steps...)
			return nil
		},
	}
	cmd.Flags().BoolVar(&folder, "folder", false, "Set up a plain folder without Git, for documents and records kept in cloud storage")
	cmd.Flags().StringVar(&config.Name, "name", "", "Project name (defaults to the repository directory name)")
	cmd.Flags().StringVar(&config.Description, "description", "", "One-line project description")
	cmd.Flags().StringVar(&config.Git.Remote, "remote", "origin", "Shared Git remote")
	cmd.Flags().StringVar(&config.Git.Development, "development", "dev", "Development branch, where day-to-day work happens")
	cmd.Flags().StringVar(&config.Git.Staging, "staging", "test", "Staging branch, deployed as preview releases")
	cmd.Flags().StringVar(&config.Git.Production, "production", "main", "Production branch")
	cmd.Flags().StringArrayVar(&templateNames, "template", nil, "Template to draw memories, skills, docs and runnables from; repeat for several (later ones win on name clashes)")
	cmd.Flags().BoolVar(&noTemplate, "no-template", false, "Set up without templates (without --template or this flag, init only lists the library's templates)")
	cmd.Flags().StringVar(&templateSource, "template-source", "", "Git URL of the template library (defaults to "+templates.DefaultSource+")")
	cmd.Flags().BoolVar(&config.Release.ProductionPR, "production-pr", false, "Release production through a pull request, which mem completes by fast-forward")
	cmd.Flags().BoolVar(&config.Release.Notes, "release-notes", false, "Release production with notes the agent drafts and the user confirms")
	cmd.Flags().BoolVar(&config.Git.SingleBranch, "single-branch", false, "Set up a project without staging and production branches: the branch you are on is the development branch, and mem makes no releases")
	cmd.Flags().BoolVar(&config.Git.Protect, "protect", true, "Install Git hooks that keep staging and production promotion-only (use --protect=false for solo projects)")
	return cmd
}

// askForTemplates stops init before it changes anything, so the user chooses the
// templates while they can still shape the project's setup.
func askForTemplates(ctx context.Context, out io.Writer, source string) error {
	lib, warning, err := templates.Open(ctx, source, true)
	if err != nil {
		return fmt.Errorf("%w; run `mem init --no-template` to set up without templates", err)
	}
	available, err := lib.Templates()
	if err != nil {
		return err
	}
	output.Heading(out, "🧩 MEM INIT: CHOOSE TEMPLATES")
	fmt.Fprintln(out, "Nothing has been set up yet.")
	fmt.Fprintf(out, "Library: %s\n", source)
	if warning != "" {
		fmt.Fprintln(out, "⚠️ "+warning)
	}
	fmt.Fprintln(out)
	rows := [][]string{{"TEMPLATE", "SETUP", "DESCRIPTION"}}
	for _, t := range available {
		setup := ""
		if t.HasSetup {
			setup = "yes"
		}
		rows = append(rows, []string{t.Name, setup, t.Summary()})
	}
	if len(available) == 0 {
		fmt.Fprintln(out, "The library has no templates yet.")
		output.Instruction(out, "1. Run the same `mem init` command again with `--no-template`.")
		return nil
	}
	table(out, rows)
	output.Instruction(out,
		"1. Show the user these templates and ask which fit this project. Several can be combined; later ones win on name clashes, and a template with a setup walks through scaffolding the project.",
		"2. Run the same `mem init` command again with `--template <name>` for each choice (repeat the flag), or with `--no-template` if none fits.",
	)
	return nil
}

// singleBranchConfig takes the branch the user is on as the development branch of a single-branch project, and
// refuses the flags that name or configure other branches.
func singleBranchConfig(cmd *cobra.Command, root string, config *project.Config) error {
	for _, flag := range []string{"development", "staging", "production", "production-pr", "release-notes"} {
		if cmd.Flags().Changed(flag) {
			return fmt.Errorf("--single-branch takes the branch you are on as the development branch and makes no releases, so it cannot be combined with --%s", flag)
		}
	}
	branch := git.CurrentBranch(cmd.Context(), root)
	if branch == "" {
		return errors.New("--single-branch takes the branch you are on as the development branch, but HEAD is detached; switch to that branch first")
	}
	config.Git.Development, config.Git.Staging, config.Git.Production = branch, "", ""
	return nil
}

// ensureSingleBranch gives a repository without commits an empty first commit on the development branch, and
// publishes that branch when the remote lacks it.
func ensureSingleBranch(ctx context.Context, root string, g project.GitConfig) ([]string, error) {
	var lines []string
	if !refExists(ctx, root, "HEAD") {
		if err := firstCommit(ctx, root, g.Development); err != nil {
			return nil, err
		}
		lines = append(lines, fmt.Sprintf("Created an empty first commit on %s", g.Development))
	}
	lines = append(lines, fmt.Sprintf("%s is the development branch, the only branch mem pushes", g.Development))
	if _, err := git.Run(ctx, root, "remote", "get-url", g.Remote); err != nil {
		return append(lines, fmt.Sprintf("No remote %s: add it and push %s so every clone shares it.", g.Remote, g.Development)), nil
	}
	if _, err := git.Run(ctx, root, "fetch", "--quiet", g.Remote); err != nil {
		return nil, fmt.Errorf("could not fetch %s: %w", g.Remote, err)
	}
	if !refExists(ctx, root, "refs/remotes/"+g.Remote+"/"+g.Development) {
		if _, err := git.Run(ctx, root, "push", "--quiet", "-u", g.Remote, g.Development+":"+g.Development); err != nil {
			return nil, fmt.Errorf("could not publish %s to %s: %w", g.Development, g.Remote, err)
		}
		lines = append(lines, fmt.Sprintf("Published %s to %s", g.Development, g.Remote))
	}
	return lines, nil
}

// ensureBranches creates missing branches in promotion order (staging from production, development from staging),
// tracking the remote's copy where one exists, publishes those the remote lacks, and switches to development.
func ensureBranches(ctx context.Context, root string, g project.GitConfig) ([]string, error) {
	if g.Development == g.Staging || g.Staging == g.Production || g.Development == g.Production {
		return nil, errors.New("the development, staging and production branches must have different names")
	}
	_, err := git.Run(ctx, root, "remote", "get-url", g.Remote)
	hasRemote := err == nil
	if hasRemote {
		if _, err := git.Run(ctx, root, "fetch", "--quiet", g.Remote); err != nil {
			return nil, fmt.Errorf("could not fetch %s: %w", g.Remote, err)
		}
	}
	var lines []string
	if !refExists(ctx, root, "HEAD") && !(hasRemote && refExists(ctx, root, "refs/remotes/"+g.Remote+"/"+g.Production)) {
		if err := firstCommit(ctx, root, g.Production); err != nil {
			return nil, err
		}
		lines = append(lines, fmt.Sprintf("Created an empty first commit on %s", g.Production))
	}
	order := []string{g.Production, g.Staging, g.Development}
	for i, branch := range order {
		switch {
		case refExists(ctx, root, "refs/heads/"+branch):
			lines = append(lines, fmt.Sprintf("%s exists", branch))
		case hasRemote && refExists(ctx, root, "refs/remotes/"+g.Remote+"/"+branch):
			if _, err := git.Run(ctx, root, "branch", "--quiet", "--track", branch, g.Remote+"/"+branch); err != nil {
				return nil, err
			}
			lines = append(lines, fmt.Sprintf("Created %s tracking %s/%s", branch, g.Remote, branch))
		case i == 0:
			return nil, fmt.Errorf("the production branch %s does not exist locally or on %s; pass --production with the branch that holds your releases (you are on %s)", branch, g.Remote, git.CurrentBranch(ctx, root))
		default:
			if _, err := git.Run(ctx, root, "branch", branch, order[i-1]); err != nil {
				return nil, err
			}
			lines = append(lines, fmt.Sprintf("Created %s from %s", branch, order[i-1]))
		}
	}
	if hasRemote {
		for _, branch := range order {
			if refExists(ctx, root, "refs/remotes/"+g.Remote+"/"+branch) {
				continue
			}
			if _, err := git.RunEnv(ctx, root, []string{release.PromoteEnv + "=1"}, "push", "--quiet", "-u", g.Remote, branch+":"+branch); err != nil {
				return nil, fmt.Errorf("could not publish %s to %s: %w", branch, g.Remote, err)
			}
			lines = append(lines, fmt.Sprintf("Published %s to %s", branch, g.Remote))
		}
	} else {
		lines = append(lines, fmt.Sprintf("No remote %s: add it and push all three branches so every clone shares them.", g.Remote))
	}
	if git.CurrentBranch(ctx, root) != g.Development {
		if _, err := git.Run(ctx, root, "switch", "--quiet", g.Development); err != nil {
			lines = append(lines, fmt.Sprintf("⚠️ Could not switch to %s (%v). Commit or stash the conflicting changes, then run `git switch %s`.", g.Development, err, g.Development))
		} else {
			lines = append(lines, fmt.Sprintf("Switched to %s", g.Development))
		}
	}
	return lines, nil
}

// firstCommit gives a repository without commits, such as a fresh clone of an empty
// GitHub repository, an empty commit on the given branch: production, or a single-branch project's development branch. It is built from the
// empty tree so files the user already staged stay staged and out of the commit.
func firstCommit(ctx context.Context, root, branch string) error {
	emptyIndex := filepath.Join(os.TempDir(), fmt.Sprintf("mem-empty-index-%d", os.Getpid()))
	defer os.Remove(emptyIndex)
	tree, err := git.RunEnv(ctx, root, []string{"GIT_INDEX_FILE=" + emptyIndex}, "write-tree")
	if err != nil {
		return err
	}
	sha, err := git.Run(ctx, root, "commit-tree", strings.TrimSpace(tree), "-m", "Initial commit")
	if err != nil {
		return fmt.Errorf("could not create the first commit (is git's user.name and user.email set?): %w", err)
	}
	if _, err := git.Run(ctx, root, "update-ref", "refs/heads/"+branch, strings.TrimSpace(sha)); err != nil {
		return err
	}
	_, err = git.Run(ctx, root, "symbolic-ref", "HEAD", "refs/heads/"+branch)
	return err
}

func refExists(ctx context.Context, root, ref string) bool {
	_, err := git.Run(ctx, root, "rev-parse", "--verify", "--quiet", ref)
	return err == nil
}

// setupCommit is the subject of the commit in which init publishes the files it wrote.
const setupCommit = "Set up mem"

// commitSetup commits the files init wrote on the development branch and pushes it, so every clone has the setup
// from the start. Files the user already had uncommitted edits in, and files Git ignores, stay out of the commit;
// uncommitted lists what the user still has to commit.
func commitSetup(ctx context.Context, p project.Project, paths, editedBefore []string) (lines, uncommitted []string) {
	dev := p.Config.Git.Development
	var commit, edited []string
	for _, path := range paths {
		switch {
		case slices.Contains(commit, path) || slices.Contains(edited, path) || settingsIgnored(ctx, p.Root, path):
		case slices.ContainsFunc(editedBefore, func(file string) bool { return file == path || strings.HasPrefix(file, path+"/") }):
			edited = append(edited, path)
		default:
			commit = append(commit, path)
		}
	}
	if len(edited) > 0 {
		lines = append(lines, fmt.Sprintf("%s already had uncommitted edits, so init left %s out of its commit.", strings.Join(edited, ", "), pronoun(len(edited))))
	}
	if branch := git.CurrentBranch(ctx, p.Root); branch != dev {
		return append(lines, fmt.Sprintf("⚠️ Nothing was committed, because this checkout is on %s, not %s.", branchName(branch), dev)), append(commit, edited...)
	}
	if len(commit) == 0 {
		return lines, edited
	}
	pushed, err := git.CommitPaths(ctx, p.Root, p.Config.Git.Remote, setupCommit, commit...)
	switch {
	case errors.Is(err, git.ErrPush):
		lines = append(lines, fmt.Sprintf("⚠️ Committed %q on %s, but the push failed (%v). Run `mem sync` to push it; tell the user if it still fails.", setupCommit, dev, err))
	case err != nil:
		return append(lines, fmt.Sprintf("⚠️ Could not commit the setup (%v).", err)), append(commit, edited...)
	case pushed:
		lines = append(lines, fmt.Sprintf("Committed %q on %s and pushed it", setupCommit, dev))
	default:
		lines = append(lines, fmt.Sprintf("Committed %q on %s (it has no upstream, so nothing was pushed)", setupCommit, dev))
	}
	return lines, edited
}

func pronoun(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

func branchName(branch string) string {
	if branch == "" {
		return "a detached HEAD"
	}
	return branch
}

func tracked(ctx context.Context, root, path string) bool {
	out, err := git.Run(ctx, root, "ls-files", "--", path)
	return err == nil && out != ""
}

// ensureIgnored adds entry to .gitignore unless a line already matches it, and reports whether it did.
func ensureIgnored(root, entry string) (bool, error) {
	path := filepath.Join(root, ".gitignore")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == entry {
			return false, nil
		}
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return true, os.WriteFile(path, []byte(text+entry+"\n"), 0o644)
}

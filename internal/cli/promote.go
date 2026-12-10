package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Benjamin-van-Heerden/mem/internal/github"
	"github.com/Benjamin-van-Heerden/mem/internal/output"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/release"
	"github.com/Benjamin-van-Heerden/mem/internal/work"
	"github.com/spf13/cobra"
)

const maxListedCommits = 30

func (a *app) promoteCommand() *cobra.Command {
	var to, version string
	var confirm bool
	cmd := &cobra.Command{
		Use:   "promote <staging|production>",
		Short: "Fast-forward staging (a preview release) or production (a release)",
		Long:  "Staging is fast-forwarded to the development branch, or to an earlier development commit with --to. Production is fast-forwarded to staging and tagged with a summary of the release. Projects with [release] notes = true in .mem/config.toml release with written notes instead: the first run drafts them in .mem/local/release-notes.md, and --confirm releases with them. Projects with [release] version_tags = true name each release with --version instead of a date tag.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			if p.Config.Git.SingleBranch {
				return release.SingleBranchError(p)
			}
			stage := args[0]
			if stage == "production" && to != "" {
				return fmt.Errorf("production always moves to what staging previewed; to release less, promote staging --to <commit> first")
			}
			if stage == "production" {
				if err := release.CheckVersion(p, version); err != nil {
					return err
				}
			} else if version != "" {
				return fmt.Errorf("--version names a production release")
			}
			out := cmd.OutOrStdout()
			var gh *github.Client
			if stage == "production" && p.Config.Release.ProductionPR {
				if gh, err = githubClient(ctx, p); err != nil {
					return err
				}
				if handled, err := promotionPR(ctx, out, p, gh, confirm); handled || err != nil {
					return err
				}
			}
			pl, err := release.Prepare(ctx, p, stage, to)
			if err != nil {
				return err
			}
			remote := p.Config.Git.Remote
			switch {
			case pl.UpToDate && to != "":
				output.Section(out, "🚀 PROMOTION")
				fmt.Fprintf(out, "%s/%s is already at %s. Nothing to promote.\n", remote, pl.Branch, to)
				return nil
			case pl.UpToDate:
				output.Section(out, "🚀 PROMOTION")
				fmt.Fprintf(out, "%s/%s already matches %s/%s. Nothing to promote.\n", remote, pl.Branch, remote, pl.Source)
				return nil
			case pl.BehindStage:
				output.Section(out, "🚀 PROMOTION")
				fmt.Fprintf(out, "%s/%s is already past that commit. Nothing to promote.\n", remote, pl.Branch)
				return nil
			case len(pl.Diverged) > 0:
				return divergedError(p, pl)
			}

			if stage == "staging" {
				retry := "mem promote staging"
				dev := p.Config.Git.Development
				fix := fmt.Sprintf("Switch to %s (`git switch %s`) and run `mem sync`, which brings the checkout to %s/%s, then run `%s` again", dev, dev, remote, dev, retry)
				if to != "" {
					retry += " --to " + to
					fix = fmt.Sprintf("Check that commit out (`git switch --detach %s`), run `%s` again, then return with `git switch %s`", to, retry, dev)
				}
				if err := checksCover(ctx, p, pl.To, fix); err != nil {
					return err
				}
				if err := runChecks(ctx, out, p, "run `"+retry+"` again"); err != nil {
					return err
				}
			}
			if pl.Tag != "" && version != "" {
				if err := release.CheckNewVersion(ctx, p.Root, version); err != nil {
					return err
				}
				pl.Tag = version
			}
			var notes string
			if pl.Tag != "" {
				if p.Config.Release.Notes {
					if !confirm {
						status, err := writeDraft(ctx, p, pl)
						if err != nil {
							return err
						}
						renderPlan(out, p, pl)
						output.Section(out, "📝 RELEASE NOTES")
						fmt.Fprintf(out, "Draft: %s (%s)\n", release.NotesPath, status)
						output.Instruction(out,
							"Nothing has been pushed yet.",
							fmt.Sprintf("1. Turn %s into a short summary of what %s delivers for its users. Keep the first line; drop the commit list unless it helps.", release.NotesPath, pl.Tag),
							"2. Show the user the notes and ask them to confirm the release.",
							confirmStep(gh != nil, version),
						)
						return nil
					}
					if notes, err = confirmedNotes(p, pl); err != nil {
						return err
					}
					// A draft kept from an earlier run can carry another tag in its heading: the day or the version
					// may have changed since.
					notes = releaseHeading.ReplaceAllString(notes, "# Release "+pl.Tag)
				} else {
					notes = release.GeneratedMessage(ctx, p, pl)
				}
				if gh != nil {
					return openPromotionPR(ctx, out, p, gh, pl, notes)
				}
			}
			local, err := release.Execute(ctx, p, pl, notes)
			if err != nil {
				return err
			}
			if pl.Tag != "" {
				os.Remove(filepath.Join(p.Root, release.NotesPath))
			}
			renderPlan(out, p, pl)
			output.Section(out, "✅ PROMOTED")
			if pl.Tag != "" {
				tagged := "a summary of its specs and commits"
				if p.Config.Release.Notes {
					tagged = "the release notes"
				}
				fmt.Fprintf(out, "Released %s: %s/%s is now at %s, tagged with %s.\n", pl.Tag, remote, pl.Branch, pl.To[:7], tagged)
				printLine(out, local)
				running := writeServers(out, projectServers(ctx, p))
				output.Instruction(out, append([]string{"Tell the user the release is out. Where CI deploys production, check the deployment before reporting it as live."}, promotionSteps(running)...)...)
			} else {
				fmt.Fprintf(out, "%s/%s is now at %s.\n", remote, pl.Branch, pl.To[:7])
				printLine(out, local)
				running := writeServers(out, projectServers(ctx, p))
				output.Instruction(out, append([]string{"Tell the user staging is updated. If this project deploys staging, check the preview before releasing; release with `mem promote production` when the user asks for it."}, promotionSteps(running)...)...)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "Promote staging only up to this development commit")
	cmd.Flags().StringVar(&version, "version", "", "Name this production release, such as v1.4.0, in a project with [release] version_tags = true")
	cmd.Flags().BoolVar(&confirm, "confirm", false, "Release production with the reviewed notes in "+release.NotesPath+", or complete an approved release pull request")
	return cmd
}

// printLine prints a line that may be empty, such as release.Execute's note on the local branch.
func printLine(out io.Writer, line string) {
	if line != "" {
		fmt.Fprintln(out, line)
	}
}

func renderPlan(out io.Writer, p project.Project, pl release.Plan) {
	remote := p.Config.Git.Remote
	title := "🚀 PREVIEW RELEASE"
	if pl.Tag != "" {
		title = "🚀 RELEASE " + pl.Tag
	}
	output.Section(out, title)
	from := "(new branch)"
	if pl.From != "" {
		from = pl.From[:7]
	}
	fmt.Fprintf(out, "%s/%s: %s → %s (from %s/%s)\n", remote, pl.Branch, from, pl.To[:7], remote, pl.Source)
	fmt.Fprintf(out, "\nCommits (%d):\n", len(pl.Commits))
	for i, c := range pl.Commits {
		if i == maxListedCommits {
			fmt.Fprintf(out, "  ... and %d more\n", len(pl.Commits)-maxListedCommits)
			break
		}
		fmt.Fprintf(out, "  %s  %s  (%s)\n", c.Hash, c.Subject, c.Author)
	}
	if len(pl.Specs) > 0 {
		fmt.Fprintf(out, "\nSpecs completed: %s\n", strings.Join(pl.Specs, ", "))
	}
	if specs, err := work.Specs(p, false); err == nil {
		var active []string
		for _, s := range specs {
			if s.Meta.Status == work.SpecActive {
				active = append(active, s.Slug)
			}
		}
		if len(active) > 0 {
			fmt.Fprintf(out, "\n⚠️ Specs still in progress: %s. Their partial work may be included; check with the user if unsure.\n", strings.Join(active, ", "))
		}
	}
	if pl.Unpushed > 0 {
		fmt.Fprintf(out, "\n⚠️ %d local commit(s) on %s are not pushed and are not included.\n", pl.Unpushed, pl.Source)
	}
}

func divergedError(p project.Project, pl release.Plan) error {
	g := p.Config.Git
	var list []string
	for _, c := range pl.Diverged {
		list = append(list, fmt.Sprintf("  %s  %s  (%s)", c.Hash, c.Subject, c.Author))
	}
	steps := fmt.Sprintf("`git switch %s`, `mem sync`, `git merge --no-ff --no-edit %s/%s`, `mem sync`, then `mem promote staging`", g.Development, g.Remote, pl.Branch)
	if pl.Stage == "production" {
		steps += " and `mem promote production`"
	}
	return fmt.Errorf("%s/%s has %d commit(s) that are not on %s, so it cannot be fast-forwarded:\n%s\nTell the user. To bring them back into the shared history, run %s", g.Remote, pl.Branch, len(pl.Diverged), pl.Source, strings.Join(list, "\n"), steps)
}

// writeDraft writes the release notes draft for pl, keeping a draft already written for the same commit so
// edits survive a re-run. It returns what it did, for the output.
func writeDraft(ctx context.Context, p project.Project, pl release.Plan) (string, error) {
	path := filepath.Join(p.Root, release.NotesPath)
	status := "drafted"
	if data, err := os.ReadFile(path); err == nil {
		commit, _ := release.DraftCommit(string(data))
		if commit == pl.To {
			return "kept: it was written for this release", nil
		}
		status = "drafted again: the previous draft was for another commit"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return status, os.WriteFile(path, []byte(release.DraftNotes(ctx, p, pl)), 0o644)
}

// confirmedNotes reads the reviewed draft, refusing one that is missing, empty or written for another commit.
func confirmedNotes(p project.Project, pl release.Plan) (string, error) {
	data, err := os.ReadFile(filepath.Join(p.Root, release.NotesPath))
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("there are no release notes to confirm; run `mem promote production` first to draft them")
	}
	if err != nil {
		return "", err
	}
	commit, notes := release.DraftCommit(string(data))
	if commit == "" {
		// Without the marker nothing says which commit the notes were reviewed for, so a release that has moved
		// on since would go out under them.
		return "", fmt.Errorf("%s has lost its first line (`<!-- mem:release … -->`), which records the commit the notes were written for. Keep a copy of your text, run `mem promote production` to draft the notes again, and leave that line in place when you put the text back", release.NotesPath)
	}
	if commit != pl.To {
		return "", fmt.Errorf("the release notes were drafted for %s, but production would now move to %s; run `mem promote production` to draft them again", commit[:7], pl.To[:7])
	}
	if notes == "" {
		return "", fmt.Errorf("%s is empty; write the release notes, or run `mem promote production` to draft them again", release.NotesPath)
	}
	return notes, nil
}

func confirmStep(pullRequest bool, version string) string {
	if pullRequest {
		return "3. When they confirm, run `mem promote production --confirm`. This project releases through a pull request: it opens one with these notes for review."
	}
	if version != "" {
		return fmt.Sprintf("3. When they confirm, run `mem promote production --version %s --confirm`.", version)
	}
	return "3. When they confirm, run `mem promote production --confirm`."
}

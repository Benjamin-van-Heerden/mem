package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Benjamin-van-Heerden/mem/internal/output"
	"github.com/Benjamin-van-Heerden/mem/internal/structure"
	"github.com/spf13/cobra"
)

const maxListedChanges = 40

func (a *app) structureCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "structure",
		Short: "Create the codebase structure doc, or show what changed since it was last updated",
		Long:  "Without a structure doc it writes the template to .mem/structure.md and prints the file tree with instructions to research the codebase and fill the doc in. With one, it lists the code files changed since the doc was last committed, most changed first, so the sections they affect can be updated. In a folder project the doc is kept by hand and nothing is measured.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			p, err := a.project(cmd)
			if err != nil {
				return err
			}
			d, err := structure.Measure(ctx, p)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			switch {
			case p.Folder() && !d.Missing:
				output.Section(out, "🗺️ STRUCTURE DOC")
				fmt.Fprintf(out, "%s is kept by hand in this folder: onboard includes it, and mem does not measure how far it has moved.\n", structure.RelPath)
				output.Instruction(out, "Update the sections your work changes when it changes how the folder is organised.")
			case p.Folder():
				if err := os.MkdirAll(filepath.Dir(structure.Path(p)), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(structure.Path(p), []byte(structure.FolderTemplate), 0o644); err != nil {
					return err
				}
				tree, err := structure.Tree(ctx, p)
				if err != nil {
					return err
				}
				output.Section(out, "🗺️ STRUCTURE DOC CREATED")
				fmt.Fprintf(out, "File: %s\n", structure.RelPath)
				output.Section(out, "🌲 FILE TREE")
				fmt.Fprintln(out, tree)
				output.Instruction(out,
					fmt.Sprintf("Look through this folder and replace every placeholder in %s. It is a factual map that every future session reads at onboard.", structure.RelPath),
					"",
					"1. Orient yourself with the file tree above. Read what explains the folder: any README, the scripts, the memories in AGENTS.md, and a sample of the documents in each area. Do not read everything. Filing and naming rules are often already written down in those.",
					"2. Write the doc. Describe patterns rather than an inventory: nothing checks this doc for drift, so leave out anything that changes as documents come and go. Live state belongs in a runnable, and the current position in todos and logs. Only state what you confirmed, omit sections that do not apply, and keep it short.",
					"3. Show the user what you wrote and ask whether it is accurate.",
				)
			case d.Missing:
				if err := os.MkdirAll(filepath.Dir(structure.Path(p)), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(structure.Path(p), []byte(structure.Template), 0o644); err != nil {
					return err
				}
				tree, err := structure.Tree(ctx, p)
				if err != nil {
					return err
				}
				output.Section(out, "🗺️ STRUCTURE DOC CREATED")
				fmt.Fprintf(out, "File: %s\n", structure.RelPath)
				output.Section(out, "🌲 FILE TREE")
				fmt.Fprintln(out, tree)
				output.Instruction(out,
					fmt.Sprintf("Research the codebase and replace every placeholder in %s. It is a factual map of the repository that every future session reads at onboard.", structure.RelPath),
					"",
					"1. Orient yourself with the file tree above. Read the manifests and configuration that exist (package.json, pyproject.toml, go.mod, Cargo.toml, Makefile, docker-compose.yml, README files, env examples) and the primary entry points.",
					"2. Explore the architecture methodically: routers or controllers, core logic, data models and schemas, storage access, configuration and widely imported shared code. Follow imports and data flow; do not read every file.",
					"3. Write the doc as a map, not a manual: a few lines per module with the files and names to start from, flows as short arrow chains, and the common changes routed to their files. Leave behaviour, edge cases and history to the code and docs. Use actual paths and names, and only state facts confirmed from the code or durable project docs. Leave out goals, motivation and future direction, and omit sections that do not apply.",
					"4. Show the user what you wrote and ask whether it is accurate, then commit it.",
				)
			case d.Editing:
				output.Section(out, "🗺️ STRUCTURE DOC")
				fmt.Fprintf(out, "%s has uncommitted edits, so it counts as up to date.\n", structure.RelPath)
				output.Instruction(out, "Finish the update and commit it with your work. That commit becomes the baseline for measuring future changes.")
			default:
				output.Section(out, "🗺️ STRUCTURE DOC")
				fmt.Fprintf(out, "Last updated in commit %s.\nCode changed since then: %d file(s), %d line(s).\n", d.Baseline[:7], len(d.Changes), d.Lines)
				if len(d.Changes) == 0 {
					fmt.Fprintln(out, "Nothing to update.")
					return nil
				}
				fmt.Fprintln(out)
				for i, c := range d.Changes {
					if i == maxListedChanges {
						fmt.Fprintf(out, "  ... and %d more\n", len(d.Changes)-maxListedChanges)
						break
					}
					fmt.Fprintf(out, "  %s (%d lines)\n", c.Path, c.Lines)
				}
				lines := []string{
					fmt.Sprintf("1. Read %s.", structure.RelPath),
					fmt.Sprintf("2. Inspect the changes listed above, e.g. `git diff %s -- <file>`, and read new files.", d.Baseline[:7]),
					"3. Update only the sections these changes affect, at the same level as the rest: replace what changed rather than adding to it, keep each entry to a few lines, and leave behaviour and edge cases to the code. Add a Common Changes route when these changes create a new kind of change. Leave unaffected sections alone.",
					"4. Commit it with your work. That commit becomes the new baseline.",
				}
				if !d.Stale() {
					lines = append([]string{"The doc is still broadly current. Update it only where these changes affect what it describes:", ""}, lines...)
				}
				output.Instruction(out, lines...)
			}
			return nil
		},
	}
}

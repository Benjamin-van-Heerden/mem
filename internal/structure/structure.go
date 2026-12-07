// Package structure maintains .mem/structure.md, the living map of the
// codebase, and measures how far the code has moved since it was last updated.
package structure

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
)

const (
	RelPath        = ".mem/structure.md"
	staleFiles     = 5
	staleLines     = 1000
	maxTreeEntries = 300
)

const Template = `# Codebase and Structure

## Overview
{One concise factual summary of the repository as found. Describe the main artifact or application type only when confirmed by repo files. Do not infer goals or intent.}

## Tech Stack
{Bullet list: languages, frameworks, key libraries, databases, and infrastructure that matter for day-to-day development.}

## Directory Layout
{Annotated tree of top-level and important nested directories, one short note each: what lives there, and whether it is source, tests, generated output, configuration, or durable project state. Do not list every file.}

## Key Modules
{For each significant module: what it is for, the files to start from, and what it depends on or what depends on it, in two to four lines. Name the main types or functions only where they are the way in. This is a map, not a manual: leave behaviour, edge cases and history to the code and docs.}

## Data Flow
{The main paths through the system as short arrow chains (a → b → c), one line or a few short bullets each. Not every branch or edge case.}

## Common Changes
{Typical changes and where they happen: for each, the files to touch and anything that must change with them, such as registration, docs or tests. For example: add a command → its file, where it is registered, the docs that list commands. Only routes confirmed from the code and the project's conventions.}

## Entry Points
{Describe how the application, service, package, or tool is started. Include development and production entry points when they differ.}

## Commands and Workflows
{Document repo-defined commands, scripts, task runners and developer workflows that are visible in repo files.}

## External Interfaces
{Describe APIs exposed, external services consumed, databases, message queues, filesystem dependencies, or other codebase boundaries. Omit this section if none apply.}

## Tests and Verification
{Describe the test layout, meaningful test categories, and the focused commands used to verify changes.}

## Conventions and Patterns
{Describe patterns that would help an agent or developer make fitting changes in this codebase. Only include patterns confirmed from the code.}
`

// FolderTemplate is the structure doc of a folder project. Nothing measures its drift, so it holds what stays true as
// documents come and go: patterns and filing rules, not an inventory.
const FolderTemplate = `# Folder Structure

## Overview
{What this folder is for, in a few factual sentences.}

## Layout
{The folder patterns and what each holds. Describe patterns such as clients/<client>/invoices/, not current contents, and keep it to what stays true as documents come and go.}

## Where Things Go
{Where a new document of each kind belongs, and how it is named and numbered.}

## Sources of Truth
{Which files are authoritative, which are originals or evidence, which are working copies or generated output, and where the current position is kept. Point to these; do not repeat what they say.}

## Tools and Commands
{Scripts and commands used here, and how to run them. Omit this section if there are none.}
`

var (
	excludedDirs = map[string]bool{
		".git": true, ".mem": true, ".agent_core": true, ".next": true, ".nuxt": true, ".pytest_cache": true, ".ruff_cache": true,
		".tox": true, ".venv": true, "__pycache__": true, "build": true, "coverage": true, "deps": true, "dist": true,
		"node_modules": true, "target": true, "vendor": true, "venv": true,
	}
	excludedSuffixes = []string{
		".md", ".lock", ".sum", ".7z", ".avif", ".bin", ".bmp", ".class", ".dll", ".dmg", ".eot", ".exe", ".gif", ".gz", ".ico",
		".jpeg", ".jpg", ".map", ".mp3", ".mp4", ".o", ".pdf", ".png", ".pyc", ".so", ".svg", ".tar", ".ttf", ".webp", ".woff", ".woff2", ".zip",
	}
	excludedNames = map[string]bool{
		".DS_Store": true, "package-lock.json": true, "pnpm-lock.yaml": true, "yarn.lock": true, "npm-shrinkwrap.json": true, "composer.lock": true,
	}
)

type Change struct {
	Path  string
	Lines int
}

type Drift struct {
	Missing  bool
	Editing  bool
	Baseline string
	Changes  []Change
	Lines    int
}

func (d Drift) Stale() bool {
	return !d.Missing && !d.Editing && (len(d.Changes) > staleFiles || d.Lines >= staleLines)
}

func Path(p project.Project) string { return filepath.Join(p.Root, RelPath) }

// Measure compares the code with the last commit that touched the structure doc.
func Measure(ctx context.Context, p project.Project) (Drift, error) {
	if _, err := os.Stat(Path(p)); os.IsNotExist(err) {
		return Drift{Missing: true}, nil
	}
	// A folder project keeps the doc by hand: new documents arrive all the time and rarely change the map.
	if p.Folder() {
		return Drift{}, nil
	}
	if status, _ := git.Run(ctx, p.Root, "status", "--porcelain", "--", RelPath); status != "" {
		return Drift{Editing: true}, nil
	}
	baseline, err := git.Run(ctx, p.Root, "log", "-1", "--format=%H", "--", RelPath)
	if err != nil || baseline == "" {
		return Drift{Editing: true}, err
	}
	d, err := ChangesSince(ctx, p, baseline)
	d.Baseline = baseline
	return d, err
}

// ChangesSince counts code changes between base and the working tree, including new untracked files.
func ChangesSince(ctx context.Context, p project.Project, base string) (Drift, error) {
	var d Drift
	changes, err := Diff(ctx, p.Root, base)
	for _, c := range changes {
		d.add(p, c.Path, c.Lines)
	}
	return d, err
}

// Diff lists every file changed between base and the working tree, including new untracked files, with its
// changed lines, most changed first. Binary files count no lines.
func Diff(ctx context.Context, root, base string) ([]Change, error) {
	var changes []Change
	numstat, err := git.Run(ctx, root, "diff", "--numstat", base)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(numstat, "\n") {
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		added, _ := strconv.Atoi(fields[0])
		deleted, _ := strconv.Atoi(fields[1])
		changes = append(changes, Change{Path: RenamedTo(fields[2]), Lines: added + deleted})
	}
	untracked, err := git.Run(ctx, root, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return changes, err
	}
	for _, file := range strings.Split(untracked, "\n") {
		if data, err := os.ReadFile(filepath.Join(root, file)); err == nil && file != "" {
			changes = append(changes, Change{Path: file, Lines: strings.Count(string(data), "\n")})
		}
	}
	sort.SliceStable(changes, func(i, j int) bool { return changes[i].Lines > changes[j].Lines })
	return changes, nil
}

func (d *Drift) add(p project.Project, file string, lines int) {
	if lines == 0 || !Relevant(file, p.Config.Structure) {
		return
	}
	d.Changes = append(d.Changes, Change{Path: file, Lines: lines})
	d.Lines += lines
}

// RenamedTo resolves numstat rename notation such as "src/{old => new}/f.go".
func RenamedTo(file string) string {
	if !strings.Contains(file, " => ") {
		return file
	}
	if open, close := strings.Index(file, "{"), strings.Index(file, "}"); open >= 0 && close > open {
		_, target, _ := strings.Cut(file[open+1:close], " => ")
		return path.Clean(file[:open] + target + file[close+1:])
	}
	_, target, _ := strings.Cut(file, " => ")
	return target
}

// Relevant reports whether a repository path counts as work, for the structure doc's drift and the work-log nudges.
// mem's records and the agent instructions never count. Ignore patterns exclude; include patterns bring back files
// the built-in rules leave out, such as Markdown in a project whose work is written in it.
func Relevant(file string, c project.StructureConfig) bool {
	if file == "AGENTS.md" || file == "CLAUDE.md" || strings.HasPrefix(file, ".mem/") || strings.HasPrefix(file, ".git/") {
		return false
	}
	if matchesAny(c.Ignore, file) {
		return false
	}
	if matchesAny(c.Include, file) {
		return true
	}
	if excludedNames[path.Base(file)] || inExcludedDir(file) {
		return false
	}
	for _, suffix := range excludedSuffixes {
		if strings.HasSuffix(strings.ToLower(file), suffix) {
			return false
		}
	}
	return true
}

// matchesAny matches file against glob patterns. A pattern without a slash matches the file name in any
// directory; otherwise it matches the whole path, with ** standing for any number of directories.
func matchesAny(patterns []string, file string) bool {
	for _, pattern := range patterns {
		if !strings.Contains(pattern, "/") {
			if matched, _ := path.Match(pattern, path.Base(file)); matched {
				return true
			}
			continue
		}
		if globMatch(strings.Split(pattern, "/"), strings.Split(file, "/")) {
			return true
		}
	}
	return false
}

func globMatch(pattern, segments []string) bool {
	if len(pattern) == 0 {
		return len(segments) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(segments); i++ {
			if globMatch(pattern[1:], segments[i:]) {
				return true
			}
		}
		return false
	}
	if len(segments) == 0 {
		return false
	}
	matched, _ := path.Match(pattern[0], segments[0])
	return matched && globMatch(pattern[1:], segments[1:])
}

func inExcludedDir(file string) bool {
	for _, dir := range strings.Split(path.Dir(file), "/") {
		if excludedDirs[dir] {
			return true
		}
	}
	return false
}

// Tree renders the repository's tracked and unignored files, or a folder project's files, as an indented tree.
func Tree(ctx context.Context, p project.Project) (string, error) {
	var files []string
	if p.Folder() {
		if err := folderFiles(p, func(rel string, _ fs.FileInfo) { files = append(files, rel) }); err != nil {
			return "", err
		}
		return renderTree(files), nil
	}
	out, err := git.Run(ctx, p.Root, "ls-files", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return "", err
	}
	for _, file := range strings.Split(out, "\n") {
		if file == "" || inExcludedDir(file) || !strings.HasSuffix(file, ".md") && !Relevant(file, project.StructureConfig{}) {
			continue
		}
		files = append(files, file)
	}
	return renderTree(files), nil
}

func renderTree(files []string) string {
	sort.Strings(files)
	var lines []string
	seen := map[string]bool{}
	for _, file := range files {
		parts := strings.Split(file, "/")
		for depth := range parts {
			key := strings.Join(parts[:depth+1], "/")
			if seen[key] {
				continue
			}
			seen[key] = true
			name := parts[depth]
			if depth < len(parts)-1 {
				name += "/"
			}
			lines = append(lines, strings.Repeat("  ", depth)+name)
		}
	}
	if len(lines) > maxTreeEntries {
		omitted := len(lines) - maxTreeEntries
		lines = append(lines[:maxTreeEntries], "... "+strconv.Itoa(omitted)+" more entries")
	}
	return strings.Join(lines, "\n")
}

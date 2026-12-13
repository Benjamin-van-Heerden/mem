package templates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/agentsmd"
	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
)

// Result describes what a sync changed. Lines are for the user; lines that start
// with ⚠️ need a decision. Paths are the repository paths that changed. Memories
// are the conventions the sync added or replaced with the template's version, and
// Changes the change notes the project has not seen.
type Result struct {
	Lines    []string
	Paths    []string
	Memories []MemoryChange
	Changes  []Change
}

// MemoryChange is a template memory written into the project; Previous is empty for a new one.
type MemoryChange struct {
	Name     string
	Template string
	Body     string
	Previous string
}

func (r *Result) changed(paths ...string) {
	for _, path := range paths {
		if !slices.Contains(r.Paths, path) {
			r.Paths = append(r.Paths, path)
		}
	}
}

// Sync reconciles the project with the items of the templates it uses: it
// installs missing items, updates items the project has not edited, records
// deletions as opt-outs and reports everything that needs a decision. It returns
// the change notes the project has not seen, except those of the adopted
// templates: a project that takes a template now starts from its current state,
// so their notes are only recorded.
func Sync(p *project.Project, lib Library, adopted ...string) (Result, error) {
	var res Result
	items, notes, err := lib.Items(p.Config.Templates.Use)
	if err != nil {
		return res, err
	}
	res.Lines = append(res.Lines, notes...)
	s, err := load(p)
	if err != nil {
		return res, err
	}
	s.res, s.stale = &res, lib.Stale

	provided := map[string]bool{}
	for _, item := range items {
		provided[item.Key()] = true
		if err := s.reconcile(item); err != nil {
			return res, err
		}
	}
	for key, rec := range s.lock {
		// A stale clone may simply not have the item yet.
		if provided[key] || s.excluded(key) || s.stale {
			continue
		}
		delete(s.lock, key)
		s.lockChanged = true
		res.Lines = append(res.Lines, fmt.Sprintf("%s %s is no longer provided by the project's templates. The project copy stays as an ordinary %s.", rec.Kind, rec.Name, rec.Kind))
	}
	changes, err := lib.Changes(p.Config.Templates.Use)
	if err != nil {
		return res, err
	}
	s.reconcileChanges(changes, adopted)
	return res, s.save()
}

type state struct {
	p      *project.Project
	agents string
	lock   map[string]LockItem
	seen   map[string]LockChange
	res    *Result
	// stale says the library clone may be older than what the project already holds (Library.Stale).
	stale         bool
	agentsChanged bool
	lockChanged   bool
	configChanged bool
}

func (s *state) excluded(key string) bool {
	return slices.Contains(s.p.Config.Templates.Exclude, key)
}

// Item states, as shown by `mem template list`.
const (
	StateExcluded   = "excluded"
	StateMissing    = "not installed"
	StateDeleted    = "deleted here"
	StateInSync     = "in sync"
	StateUpdated    = "template updated"
	StateLocalEdits = "local edits"
	StateBothEdited = "edited on both sides"
	StateDiffers    = "differs, not tracked"
)

type ItemStatus struct {
	Item  Item
	State string
}

// Status reports the state of each item the project's templates provide, without changing anything.
func Status(p *project.Project, lib Library) ([]ItemStatus, error) {
	items, _, err := lib.Items(p.Config.Templates.Use)
	if err != nil {
		return nil, err
	}
	s, err := load(p)
	if err != nil {
		return nil, err
	}
	var statuses []ItemStatus
	for _, item := range items {
		st, _, err := s.classify(item)
		if err != nil {
			return nil, err
		}
		statuses = append(statuses, ItemStatus{Item: item, State: st})
	}
	return statuses, nil
}

func (s *state) classify(item Item) (string, string, error) {
	key := item.Key()
	if s.excluded(key) {
		return StateExcluded, "", nil
	}
	rec, recorded := s.lock[key]
	template, err := templateHash(item)
	if err != nil {
		return "", "", err
	}
	local, exists, err := s.localHash(item.Kind, item.Name)
	if err != nil {
		return "", "", err
	}
	switch {
	case !exists && !recorded:
		return StateMissing, template, nil
	case !exists:
		return StateDeleted, template, nil
	case local == template:
		return StateInSync, template, nil
	case recorded && local == rec.Hash:
		return StateUpdated, template, nil
	case recorded && template == rec.Hash:
		return StateLocalEdits, template, nil
	case recorded:
		return StateBothEdited, template, nil
	default:
		return StateDiffers, template, nil
	}
}

func (s *state) reconcile(item Item) error {
	key := item.Key()
	st, template, err := s.classify(item)
	if err != nil {
		return err
	}
	rec, recorded := s.lock[key]
	if s.stale && (st == StateUpdated || st == StateBothEdited) {
		// Against a clone that was not refreshed, "the template changed" may mean that a teammate's sync already
		// brought a newer version than the clone has: installing the clone's copy would take the project back.
		return nil
	}
	promote := fmt.Sprintf("`mem template promote %s %s`", item.Kind, item.Name)
	reset := fmt.Sprintf("`mem template reset %s %s`", item.Kind, item.Name)
	switch st {
	case StateExcluded:
		if recorded {
			delete(s.lock, key)
			s.lockChanged = true
		}
	case StateMissing:
		if err := s.install(item, true); err != nil {
			s.res.Lines = append(s.res.Lines, fmt.Sprintf("⚠️ Could not add %s %s from %s: %v. Tell the user; the template copy needs fixing.", item.Kind, item.Name, item.Template, err))
			return nil
		}
		s.record(item, template)
		s.noteMemory(item, "")
		s.res.Lines = append(s.res.Lines, fmt.Sprintf("Added %s %s from %s.", item.Kind, item.Name, item.Template))
	case StateDeleted:
		delete(s.lock, key)
		s.lockChanged = true
		s.p.Config.Templates.Exclude = append(s.p.Config.Templates.Exclude, key)
		s.configChanged = true
		// An entry that still runs the deleted script would fail at every onboard.
		if path := filepath.ToSlash(RunnablePath(item.Name)); item.Kind == Runnable && s.p.Config.Runnables[item.Name] == path {
			delete(s.p.Config.Runnables, item.Name)
		}
		s.res.Lines = append(s.res.Lines, fmt.Sprintf("%s %s was deleted in this project, so it is now excluded from %s and will not come back. To restore it, remove %q from [templates] exclude in .mem/config.toml.", capitalize(item.Kind), item.Name, item.Template, key))
	case StateInSync:
		if !recorded || rec.Hash != template || rec.Template != item.Template {
			s.record(item, template)
		}
	case StateUpdated:
		previous, _ := agentsmdMemories(s.agents)
		if err := s.install(item, false); err != nil {
			s.res.Lines = append(s.res.Lines, fmt.Sprintf("⚠️ Could not update %s %s from %s: %v. Tell the user; the template copy needs fixing.", item.Kind, item.Name, item.Template, err))
			return nil
		}
		s.record(item, template)
		s.noteMemory(item, previous[item.Name])
		s.res.Lines = append(s.res.Lines, fmt.Sprintf("Updated %s %s from %s.", item.Kind, item.Name, item.Template))
	case StateLocalEdits:
		s.res.Lines = append(s.res.Lines, fmt.Sprintf("%s %s has local edits that %s does not have. If they would help similar projects, suggest promoting them to the user: %s.", capitalize(item.Kind), item.Name, item.Template, promote))
	case StateBothEdited:
		s.res.Lines = append(s.res.Lines, fmt.Sprintf("⚠️ %s %s was edited both in this project and in %s, so it was left as it is. Tell the user, and ask which to keep: this project's version (%s, which replaces the template's) or the template's (%s, which replaces the local edits).", capitalize(item.Kind), item.Name, item.Template, promote, reset))
	case StateDiffers:
		s.res.Lines = append(s.res.Lines, fmt.Sprintf("⚠️ This project already has a %s named %s that differs from the one in %s, so it was left as it is. Tell the user, and ask which to keep: this project's version (%s) or the template's (%s).", item.Kind, item.Name, item.Template, promote, reset))
	}
	return nil
}

func (s *state) noteMemory(item Item, previous string) {
	if item.Kind != Memory {
		return
	}
	body, _ := agentsmdMemories(s.agents)
	s.res.Memories = append(s.res.Memories, MemoryChange{Name: item.Name, Template: item.Template, Body: strings.TrimSpace(body[item.Name]), Previous: strings.TrimSpace(previous)})
}

func (s *state) record(item Item, hash string) {
	s.lock[item.Key()] = LockItem{Kind: item.Kind, Name: item.Name, Template: item.Template, Hash: hash}
	s.lockChanged = true
}

// install writes the template's copy of item into the project. enable also gives a runnable its [runnables] entry,
// as when it is first installed; an update leaves the entry alone, so a runnable the project turned off by removing
// its entry stays off.
func (s *state) install(item Item, enable bool) error {
	switch item.Kind {
	case Memory:
		body, err := os.ReadFile(item.Path)
		if err != nil {
			return err
		}
		updated, err := agentsmd.SetMemory(s.agents, item.Name, string(body))
		if err != nil {
			return err
		}
		s.agents, s.agentsChanged = updated, true
		return nil
	case Skill:
		dest := filepath.Join(s.p.Root, SkillPath(item.Name))
		if err := os.RemoveAll(dest); err != nil {
			return err
		}
		if err := copyTree(item.Path, dest, nil); err != nil {
			return err
		}
		s.res.changed(filepath.ToSlash(SkillPath(item.Name)))
		if line, path := linkSkill(s.p.Root, item.Name); line != "" {
			s.res.Lines = append(s.res.Lines, line)
		} else if path != "" {
			s.res.changed(path)
		}
		return nil
	case Runnable:
		path := filepath.ToSlash(RunnablePath(item.Name))
		if err := installRunnable(item.Path, filepath.Join(s.p.Root, path)); err != nil {
			return err
		}
		s.res.changed(path)
		// Only the config makes a runnable run. An entry the project already has, perhaps with its own interpreter,
		// stays as it is.
		if _, ok := s.p.Config.Runnables[item.Name]; !ok && enable {
			if s.p.Config.Runnables == nil {
				s.p.Config.Runnables = map[string]string{}
			}
			s.p.Config.Runnables[item.Name] = path
			s.configChanged = true
		}
		return nil
	default:
		dest := filepath.Join(s.p.Root, DocPath(item.Name))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := copyFile(item.Path, dest); err != nil {
			return err
		}
		s.res.changed(filepath.ToSlash(DocPath(item.Name)))
		return nil
	}
}

func (s *state) localHash(kind, name string) (string, bool, error) {
	if kind == Memory {
		memories, err := agentsmdMemories(s.agents)
		if err != nil {
			return "", false, err
		}
		body, ok := memories[name]
		if !ok {
			return "", false, nil
		}
		return hashBytes([]byte(body)), true, nil
	}
	path := filepath.Join(s.p.Root, localPath(kind, name))
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	hash, err := hashTree(path, ignoredFiles(s.p.Root, localPath(kind, name)))
	return hash, err == nil, err
}

// ignoredFiles lists the files under rel that the project's ignore rules keep out of Git, by absolute path: build
// output and secrets that using a skill leaves in its folder, such as __pycache__ or .env. They are no part of the
// item: they do not count as local edits, and a promotion does not send them to the library.
func ignoredFiles(root, rel string) map[string]bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := git.Run(ctx, root, "ls-files", "--others", "--ignored", "--exclude-standard", "-z", "--", rel)
	if err != nil || out == "" {
		return nil
	}
	ignored := map[string]bool{}
	for _, file := range strings.Split(strings.TrimRight(out, "\x00"), "\x00") {
		ignored[filepath.Join(root, filepath.FromSlash(file))] = true
	}
	return ignored
}

func agentsmdMemories(text string) (map[string]string, error) {
	memories, err := agentsmd.Memories(text)
	if err != nil {
		return nil, err
	}
	bodies := map[string]string{}
	for _, m := range memories {
		bodies[m.Name] = m.Body
	}
	return bodies, nil
}

func (s *state) save() error {
	if s.agentsChanged {
		if err := os.WriteFile(filepath.Join(s.p.Root, "AGENTS.md"), []byte(s.agents), 0o644); err != nil {
			return err
		}
		s.res.changed("AGENTS.md")
	}
	if s.configChanged {
		if err := project.WriteConfig(s.p.Root, s.p.Config); err != nil {
			return err
		}
		s.res.changed(".mem/config.toml")
	}
	if s.lockChanged {
		if err := writeLock(s.p.Root, s.lock, s.seen); err != nil {
			return err
		}
		s.res.changed(LockPath)
	}
	sort.Strings(s.res.Paths)
	return nil
}

func SkillPath(name string) string    { return filepath.Join(".agents", "skills", name) }
func DocPath(name string) string      { return filepath.Join(".mem", "docs", name+".md") }
func RunnablePath(name string) string { return filepath.Join(".mem", "runnables", name) }

// installRunnable writes a template's script with LF line endings, so its
// shebang works from a CRLF checkout of the library, and with the executable
// bit onboard requires before it runs a runnable.
func installRunnable(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(to, bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), 0o755); err != nil {
		return err
	}
	return os.Chmod(to, 0o755)
}

// LinkSkills links every skill in .agents/skills that .claude/skills lacks, such as one an agent
// wrote by hand rather than a template installing it, so Claude Code finds it too. It returns the
// links it made and a warning for each link it could not make.
func LinkSkills(root string) (created, warnings []string) {
	paths, _ := filepath.Glob(filepath.Join(root, SkillPath("*"), "SKILL.md"))
	for _, path := range paths {
		if warning, link := linkSkill(root, filepath.Base(filepath.Dir(path))); warning != "" {
			warnings = append(warnings, warning)
		} else if link != "" {
			created = append(created, link)
		}
	}
	return created, warnings
}

// linkSkill makes .claude/skills/<name> point at .agents/skills/<name> so Claude
// Code finds the skill. It returns a warning line when the link cannot be made,
// or the link's path when it was created.
func linkSkill(root, name string) (warning, created string) {
	link := filepath.Join(".claude", "skills", name)
	abs := filepath.Join(root, link)
	if _, err := os.Lstat(abs); err == nil {
		return "", ""
	}
	target := filepath.Join("..", "..", SkillPath(name))
	err := os.MkdirAll(filepath.Dir(abs), 0o755)
	if err == nil {
		err = os.Symlink(target, abs)
	}
	if err != nil {
		return fmt.Sprintf("⚠️ Could not link %s to %s (%v). Tell the user; Claude Code only finds the skill once that link exists, or once the skill is copied there.", filepath.ToSlash(link), filepath.ToSlash(target), err), ""
	}
	return "", filepath.ToSlash(link)
}

func templateHash(item Item) (string, error) {
	if item.Kind == Memory {
		body, err := os.ReadFile(item.Path)
		if err != nil {
			return "", err
		}
		return hashBytes([]byte(strings.TrimSpace(string(body)))), nil
	}
	return hashPath(item.Path)
}

// hashBytes ignores carriage returns, so checkouts with CRLF line endings
// (Git's autocrlf on Windows) hash the same as LF ones.
func hashBytes(data []byte) string {
	sum := sha256.Sum256(bytes.ReplaceAll(data, []byte("\r"), nil))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// hashPath hashes a file's content, or a directory's relative paths and file contents.
func hashPath(path string) (string, error) { return hashTree(path, nil) }

// hashTree is hashPath without the files in skip, which are named by absolute path.
func hashTree(path string, skip map[string]bool) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		return hashBytes(data), nil
	}
	h := sha256.New()
	err = filepath.WalkDir(path, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".DS_Store" || skip[file] {
			return err
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(path, file)
		fmt.Fprintf(h, "%s\x00%s\x00", filepath.ToSlash(rel), hashBytes(data))
		return nil
	})
	if err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// copyTree copies a directory without the files in skip, which are named by absolute path. A directory is made
// only once a file goes into it, so one that holds nothing but skipped files is not copied.
func copyTree(from, to string, skip map[string]bool) error {
	return filepath.WalkDir(from, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".DS_Store" || skip[file] {
			return err
		}
		rel, _ := filepath.Rel(from, file)
		dest := filepath.Join(to, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		return copyFile(file, dest)
	})
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, info.Mode().Perm())
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

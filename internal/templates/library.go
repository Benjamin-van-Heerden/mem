// Package templates draws memories, skills, docs and runnables from a Git
// template library into a project, and promotes project items back into the library.
package templates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/pelletier/go-toml/v2"
)

const networkTimeout = 20 * time.Second

// DefaultSource is the template library used when neither a flag nor the project names one.
const DefaultSource = "https://github.com/Benjamin-van-Heerden/mem-templates.git"

const (
	Memory   = "memory"
	Skill    = "skill"
	Doc      = "doc"
	Runnable = "runnable"
)

var Kinds = []string{Memory, Skill, Doc, Runnable}

// Library is a local clone of a template library repository.
type Library struct {
	Source string
	Dir    string
	// Stale marks a clone that was not brought up to date with its remote: the refresh failed, or was not asked
	// for. It may be older than what the project already has from a teammate's sync, so Sync installs what is
	// missing from it and takes no update or removal from it.
	Stale bool
}

type Template struct {
	Name        string
	Description string
	HasSetup    bool
	// Invalid holds what is wrong with the template's template.toml, or "".
	Invalid string
}

// Item is one memory, skill, doc or runnable provided by a template.
type Item struct {
	Kind     string
	Name     string
	Template string
	Path     string
}

func (i Item) Key() string { return i.Kind + ":" + i.Name }

var unsafe = regexp.MustCompile(`[^A-Za-z0-9]+`)

// Open returns the cached clone of source, cloning it on first use. With pull, it brings the clone to what the
// remote holds; when that fails, the warning says so and the library is marked Stale, so callers can continue
// with the cached copy without taking updates from it.
func Open(ctx context.Context, source string, pull bool) (Library, string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return Library{}, "", err
	}
	lib := Library{Source: source, Dir: filepath.Join(cache, "mem", "templates", cacheName(source))}
	netCtx, cancel := context.WithTimeout(ctx, networkTimeout)
	defer cancel()
	if _, err := os.Stat(filepath.Join(lib.Dir, ".git")); err != nil {
		return lib, "", lib.clone(netCtx)
	}
	if !pull {
		lib.Stale = true
		return lib, "", nil
	}
	if err := lib.refresh(netCtx); err != nil {
		first, _, _ := strings.Cut(err.Error(), "\n")
		lib.Stale = true
		return lib, fmt.Sprintf("Could not update the template library from %s (%s); using the cached copy, from which no template update is taken.", source, first), nil
	}
	return lib, "", nil
}

func (l Library) clone(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(l.Dir), 0o755); err != nil {
		return err
	}
	if _, err := git.Run(ctx, filepath.Dir(l.Dir), "clone", "--quiet", l.Source, l.Dir); err != nil {
		os.RemoveAll(l.Dir)
		return fmt.Errorf("could not clone the template library %s: %w", l.Source, err)
	}
	return nil
}

// refresh brings the clone to exactly what the library's remote holds. The clone is mem's own, so whatever else
// is in it is discarded: files a failed promotion left behind, or a history the remote has since replaced by a
// force-push, which a fast-forward pull would refuse for ever. It fails only when the remote cannot be reached.
func (l Library) refresh(ctx context.Context) error {
	if _, err := git.Run(ctx, l.Dir, "fetch", "--prune", "--quiet", "origin"); err != nil {
		return err
	}
	if l.discard(ctx) == nil {
		return nil
	}
	// The branch the clone is on is gone from the remote, as after the default branch was renamed. A library
	// without any commit yet has nothing to move to and is fine as it is.
	if refs, _ := git.Run(ctx, l.Dir, "for-each-ref", "--count=1", "refs/remotes/origin"); refs == "" {
		return nil
	}
	if err := os.RemoveAll(l.Dir); err != nil {
		return err
	}
	return l.clone(ctx)
}

// discard drops everything in the clone that its remote branch does not have.
func (l Library) discard(ctx context.Context) error {
	if _, err := git.Run(ctx, l.Dir, "reset", "--quiet", "--hard", "@{upstream}"); err != nil {
		return err
	}
	_, err := git.Run(ctx, l.Dir, "clean", "--quiet", "-fd")
	return err
}

// Summary is the template's description for a listing, or what is wrong with its template.toml.
func (t Template) Summary() string {
	if t.Invalid != "" {
		return "⚠️ its template.toml does not parse: " + t.Invalid
	}
	return t.Description
}

// cacheName keeps clone paths short (Windows limits path length): the
// repository name plus a hash of the full source.
func cacheName(source string) string {
	base := strings.TrimSuffix(path.Base(strings.ReplaceAll(source, "\\", "/")), ".git")
	sum := sha256.Sum256([]byte(source))
	return strings.Trim(unsafe.ReplaceAllString(base, "_"), "_") + "-" + hex.EncodeToString(sum[:4])
}

// Templates lists the directories that contain a template.toml. One that does not parse is listed with Invalid set
// rather than failing the list: a typo in one template must not stop every project that uses the library.
func (l Library) Templates() ([]Template, error) {
	entries, err := os.ReadDir(l.Dir)
	if err != nil {
		return nil, err
	}
	var templates []Template
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(l.Dir, e.Name(), "template.toml"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var meta struct {
			Description string `toml:"description"`
		}
		invalid := ""
		if err := toml.Unmarshal(data, &meta); err != nil {
			invalid, _, _ = strings.Cut(err.Error(), "\n")
		}
		_, err = os.Stat(filepath.Join(l.Dir, e.Name(), setupFile))
		templates = append(templates, Template{Name: e.Name(), Description: meta.Description, HasSetup: err == nil, Invalid: invalid})
	}
	return templates, nil
}

// Items lists the items of the named templates. When templates provide the same
// item, the later one wins; each such case is described in the returned notes.
func (l Library) Items(names []string) ([]Item, []string, error) {
	available, err := l.Templates()
	if err != nil {
		return nil, nil, err
	}
	known := map[string]bool{}
	for _, t := range available {
		known[t.Name] = true
	}
	byKey := map[string]Item{}
	var notes []string
	for _, name := range names {
		if !known[name] {
			return nil, nil, fmt.Errorf("the template library has no template %q; see `mem template list`", name)
		}
		items, err := l.templateItems(name)
		if err != nil {
			return nil, nil, err
		}
		for _, item := range items {
			if prev, ok := byKey[item.Key()]; ok {
				notes = append(notes, fmt.Sprintf("%s %s comes from %s, overriding %s.", item.Kind, item.Name, item.Template, prev.Template))
			}
			byKey[item.Key()] = item
		}
	}
	items := make([]Item, 0, len(byKey))
	for _, item := range byKey {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Key() < items[j].Key() })
	return items, notes, nil
}

func (l Library) templateItems(name string) ([]Item, error) {
	var items []Item
	for _, kind := range Kinds {
		dir := filepath.Join(l.Dir, name, kindDir(kind))
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			itemName, ok := itemName(kind, e)
			if !ok {
				continue
			}
			items = append(items, Item{Kind: kind, Name: itemName, Template: name, Path: filepath.Join(dir, e.Name())})
		}
	}
	return items, nil
}

// ItemPath is where an item of a template lives in the library.
func (l Library) ItemPath(template, kind, name string) string {
	if kind == Skill || kind == Runnable {
		return filepath.Join(l.Dir, template, kindDir(kind), name)
	}
	return filepath.Join(l.Dir, template, kindDir(kind), name+".md")
}

func kindDir(kind string) string {
	switch kind {
	case Memory:
		return "memories"
	case Skill:
		return "skills"
	case Runnable:
		return "runnables"
	default:
		return "docs"
	}
}

func itemName(kind string, e os.DirEntry) (string, bool) {
	if strings.HasPrefix(e.Name(), ".") {
		return "", false
	}
	switch kind {
	case Skill:
		return e.Name(), e.IsDir()
	case Runnable:
		return e.Name(), !e.IsDir()
	}
	name, ok := strings.CutSuffix(e.Name(), ".md")
	return name, ok && !e.IsDir()
}

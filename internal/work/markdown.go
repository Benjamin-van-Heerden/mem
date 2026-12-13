package work

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"go.yaml.in/yaml/v3"
)

func ReadMarkdown(path string, meta any) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return parseMarkdown(path, data, meta)
}

// parseMarkdown decodes the YAML frontmatter of data into meta and returns the body; path is only used in errors.
func parseMarkdown(path string, data []byte, meta any) (string, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return "", fmt.Errorf("%s has no YAML frontmatter", path)
	}
	front, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return "", fmt.Errorf("%s has unterminated YAML frontmatter", path)
	}
	if err := yaml.Unmarshal([]byte(front), meta); err != nil {
		if yaml.Unmarshal([]byte(quoteBrokenValues(front)), meta) != nil {
			first, _, _ := strings.Cut(err.Error(), "\n")
			return "", fmt.Errorf("%s has invalid frontmatter: %s", path, first)
		}
	}
	return strings.TrimLeft(body, "\n"), nil
}

var frontmatterLine = regexp.MustCompile(`^([A-Za-z_]+): +(.+)$`)

// quoteBrokenValues quotes each top-level value that is not valid YAML as written, as when a title edited by hand
// holds a colon (`title: Fix: login redirect`). mem quotes what it writes, so this only repairs hand edits.
func quoteBrokenValues(front string) string {
	lines := strings.Split(front, "\n")
	for i, line := range lines {
		m := frontmatterLine.FindStringSubmatch(line)
		var probe map[string]any
		if m != nil && yaml.Unmarshal([]byte(line), &probe) != nil {
			lines[i] = m[1] + ": " + strconv.Quote(strings.TrimSpace(m[2]))
		}
	}
	return strings.Join(lines, "\n")
}

// Unreadable lists the record files that cannot be read, such as one whose frontmatter was removed by hand, each
// with what is wrong. The listings leave such records out rather than fail, so one broken file does not take down
// every command; a task is the exception, since leaving it out would let its spec complete without it.
func Unreadable(p project.Project) []string {
	var files []string
	for _, pattern := range []string{"todos/*.md", "logs/*.md", "specs/*/spec.md", "specs/archive/*/spec.md"} {
		matches, _ := filepath.Glob(p.Path(filepath.FromSlash(pattern)))
		files = append(files, matches...)
	}
	var lines []string
	for _, file := range files {
		var meta map[string]any
		if _, err := ReadMarkdown(file, &meta); err != nil {
			lines = append(lines, strings.Replace(err.Error(), file, p.Rel(file), 1))
		}
	}
	return lines
}

func WriteMarkdown(path string, meta any, body string) error {
	var front bytes.Buffer
	enc := yaml.NewEncoder(&front)
	enc.SetIndent(2)
	if err := enc.Encode(meta); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	content := "---\n" + front.String() + "---\n\n" + strings.TrimSpace(body) + "\n"
	return os.WriteFile(path, []byte(content), 0o644)
}

func now() string {
	return time.Now().Format(time.RFC3339)
}

// earlier reports whether timestamp a is before b. Timestamps are compared as instants: as text, 12:39+02:00 would
// sort after 10:40Z, which is a minute later. One that does not parse falls back to text order.
func earlier(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, a)
	tb, errB := time.Parse(time.RFC3339, b)
	if errA != nil || errB != nil {
		return a < b
	}
	return ta.Before(tb)
}

type named interface {
	slug() string
	title() string
}

// resolve finds an item by exact slug, then case-insensitive title. A slug that only starts with the reference is
// offered in the error and never acted on: `update_docs` must not reach `update_docs_2` once the first is gone.
func resolve[T named](kind, ref string, items []T) (T, error) {
	var zero T
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return zero, fmt.Errorf("name the %s by its slug or title; run `mem %s list` to see what exists", kind, kind)
	}
	for _, item := range items {
		if item.slug() == ref {
			return item, nil
		}
	}
	var matches []T
	for _, item := range items {
		if strings.EqualFold(item.title(), ref) {
			matches = append(matches, item)
		}
	}
	slugs := func(found []T) string {
		names := make([]string, len(found))
		for i, m := range found {
			names[i] = m.slug()
		}
		return strings.Join(names, ", ")
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		var near []T
		for _, item := range items {
			if strings.HasPrefix(item.slug(), ref) {
				near = append(near, item)
			}
		}
		if len(near) > 0 {
			return zero, fmt.Errorf("no %s is named %q. Did you mean %s? Use the full slug", kind, ref, slugs(near))
		}
		return zero, fmt.Errorf("no %s matches %q; run `mem %s list` to see what exists", kind, ref, kind)
	}
	return zero, fmt.Errorf("%q matches several %ss: %s; use the full slug", ref, kind, slugs(matches))
}

// maxSlugWords caps record slugs so they stay easy to type; the full title still resolves.
const maxSlugWords = 5

var fillerWords = map[string]bool{"a": true, "an": true, "the": true, "of": true, "to": true, "into": true, "for": true, "and": true, "or": true, "in": true, "on": true, "with": true, "from": true, "by": true, "at": true}

var titleWords = regexp.MustCompile(`[\s/\\.:,;]+`)

// recordSlug turns a title into a short slug: filler and repeated words dropped, at most
// maxSlugWords words. A hyphenated word counts as one word so the cap never splits it.
func recordSlug(title string) string {
	var words, kept []string
	seen := map[string]bool{}
	for _, field := range titleWords.Split(title, -1) {
		w := project.Slugify(field)
		if w == "" {
			continue
		}
		words = append(words, w)
		if !fillerWords[w] && !seen[w] {
			kept = append(kept, w)
			seen[w] = true
		}
	}
	if len(kept) == 0 {
		kept = words
	}
	return strings.Join(kept[:min(len(kept), maxSlugWords)], "_")
}

func uniqueSlug(base string, exists func(string) bool) (string, error) {
	if base == "" {
		return "", errors.New("title must contain letters or digits")
	}
	slug := base
	for i := 2; exists(slug); i++ {
		slug = fmt.Sprintf("%s_%d", base, i)
	}
	return slug, nil
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

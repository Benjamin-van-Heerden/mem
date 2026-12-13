package work

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Benjamin-van-Heerden/mem/internal/project"
)

// TodoMeta describes a todo. A todo has no states: it is open until it is done, and then it is deleted.
type TodoMeta struct {
	Title string `yaml:"title"`
	// Priority is one of Priorities; a todo without one is medium.
	Priority string `yaml:"priority,omitempty"`
	Created  string `yaml:"created_at"`
	// Reviewed is when someone last confirmed the todo is still needed, by setting its priority.
	Reviewed string `yaml:"reviewed_at,omitempty"`
}

// StaleAfter is how long a spec or todo may stand still before mem raises it, and how often an unreviewed todo
// climbs one priority level.
const StaleAfter = 14 * 24 * time.Hour

// Priorities are a todo's priorities, most urgent first. A critical todo is taken up right after onboard.
var Priorities = []string{"critical", "high", "medium", "low"}

const DefaultPriority = "medium"

// CheckPriority rejects anything but one of Priorities.
func CheckPriority(priority string) error {
	if !slices.Contains(Priorities, priority) {
		return fmt.Errorf("unknown priority %q; use one of %v", priority, Priorities)
	}
	return nil
}

// Priority is the todo's priority, medium when none is recorded.
func (t Todo) Priority() string {
	if t.Meta.Priority == "" {
		return DefaultPriority
	}
	return t.Meta.Priority
}

// LastReviewed is when the todo was last reviewed, or created when it never was; zero when neither time parses.
func (t Todo) LastReviewed() time.Time {
	for _, stamp := range []string{t.Meta.Reviewed, t.Meta.Created} {
		if at, err := time.Parse(time.RFC3339, stamp); err == nil {
			return at
		}
	}
	return time.Time{}
}

// unreviewed is how long the todo has gone without a review, or 0 when that is unknown.
func (t Todo) unreviewed(now time.Time) time.Duration {
	at := t.LastReviewed()
	if at.IsZero() {
		return 0
	}
	return now.Sub(at)
}

// DueForReview reports whether nobody has looked at the todo for longer than StaleAfter.
func (t Todo) DueForReview(now time.Time) bool {
	return t.unreviewed(now) > StaleAfter
}

// EffectivePriority is the priority the todo is shown and sorted by: its own, raised one level for every full
// StaleAfter it goes unreviewed beyond the first. Raising stops at high, because a critical todo takes over the
// next session; it is computed, never written, so the file only changes when someone decides.
func (t Todo) EffectivePriority(now time.Time) (priority string, raised bool) {
	own := t.Priority()
	rank, high := priorityRank(own), priorityRank("high")
	steps := int(t.unreviewed(now)/StaleAfter) - 1
	if steps <= 0 || rank <= high {
		return own, false
	}
	return Priorities[max(rank-steps, high)], true
}

// PriorityLabel shows the effective priority, naming the todo's own when it was raised: "high (raised from medium)".
func (t Todo) PriorityLabel(now time.Time) string {
	priority, raised := t.EffectivePriority(now)
	if raised {
		return fmt.Sprintf("%s (raised from %s)", priority, t.Priority())
	}
	return priority
}

func priorityRank(priority string) int {
	if i := slices.Index(Priorities, priority); i >= 0 {
		return i
	}
	return slices.Index(Priorities, DefaultPriority)
}

type Todo struct {
	Slug string
	Path string
	Meta TodoMeta
	Body string
}

func (t Todo) slug() string  { return t.Slug }
func (t Todo) title() string { return t.Meta.Title }

func todosDir(p project.Project) string { return p.Path("todos") }

func Todos(p project.Project) ([]Todo, error) {
	entries, err := os.ReadDir(todosDir(p))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var todos []Todo
	for _, e := range entries {
		slug, ok := strings.CutSuffix(e.Name(), ".md")
		if !ok || e.IsDir() {
			continue
		}
		t := Todo{Slug: slug, Path: filepath.Join(todosDir(p), e.Name())}
		if t.Body, err = ReadMarkdown(t.Path, &t.Meta); err != nil {
			continue // reported by Unreadable
		}
		todos = append(todos, t)
	}
	// Most urgent first, by effective priority; the longest unreviewed first within a priority.
	at := time.Now()
	sort.SliceStable(todos, func(i, j int) bool {
		a, _ := todos[i].EffectivePriority(at)
		b, _ := todos[j].EffectivePriority(at)
		if a, b := priorityRank(a), priorityRank(b); a != b {
			return a < b
		}
		return todos[i].LastReviewed().Before(todos[j].LastReviewed())
	})
	return todos, nil
}

func FindTodo(p project.Project, ref string) (Todo, error) {
	todos, err := Todos(p)
	if err != nil {
		return Todo{}, err
	}
	return resolve("todo", ref, todos)
}

// NewTodo records a todo; an empty priority leaves it at the default.
func NewTodo(p project.Project, title, description, priority string) (Todo, error) {
	if priority != "" {
		if err := CheckPriority(priority); err != nil {
			return Todo{}, err
		}
	}
	slug, err := uniqueSlug(recordSlug(title), func(s string) bool {
		return pathExists(filepath.Join(todosDir(p), s+".md"))
	})
	if err != nil {
		return Todo{}, err
	}
	t := Todo{Slug: slug, Path: filepath.Join(todosDir(p), slug+".md"), Body: description}
	t.Meta = TodoMeta{Title: title, Priority: priority, Created: now()}
	return t, WriteMarkdown(t.Path, t.Meta, t.Body)
}

// SetTodoPriority records the todo's priority and marks it reviewed: choosing a priority, even the same one, is how
// someone confirms the todo is still needed.
func SetTodoPriority(t Todo, priority string) (Todo, error) {
	if err := CheckPriority(priority); err != nil {
		return t, err
	}
	t.Meta.Priority = priority
	t.Meta.Reviewed = now()
	return t, WriteMarkdown(t.Path, t.Meta, t.Body)
}

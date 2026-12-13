package templates

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
)

// Promote copies the project's item into a template of the library, commits
// and pushes the library, and records the item as in sync. template may be
// empty when the lock or the project's single template decides it. Promoting to
// a template the project does not use yet creates it if needed and adds it to
// the project.
func Promote(ctx context.Context, p *project.Project, lib Library, kind, name, template string) (res Result, err error) {
	if !slices.Contains(Kinds, kind) {
		return res, fmt.Errorf("unknown kind %q; use memory, skill, doc or runnable", kind)
	}
	s, err := load(p)
	if err != nil {
		return res, err
	}
	s.res = &res
	key := kind + ":" + name
	if template == "" {
		switch rec, ok := s.lock[key]; {
		case ok:
			template = rec.Template
		case len(p.Config.Templates.Use) == 1:
			template = p.Config.Templates.Use[0]
		default:
			return res, fmt.Errorf("%s %s does not come from a template and this project uses %d templates; choose one with --to <template>", kind, name, len(p.Config.Templates.Use))
		}
	}
	if _, exists, err := s.localHash(kind, name); err != nil {
		return res, err
	} else if !exists {
		return res, fmt.Errorf("this project has no %s named %s", kind, name)
	}

	netCtx, cancel := context.WithTimeout(ctx, networkTimeout)
	defer cancel()
	if err := lib.refresh(netCtx); err != nil {
		return res, fmt.Errorf("could not update the template library before promoting: %w", err)
	}
	if winner := overriding(lib, p.Config.Templates.Use, template, kind, name); winner != "" {
		return res, fmt.Errorf("in this project %s %s comes from %s, which [templates] use lists after %s, so the next sync would replace what you promote to %s with the copy from %s. Promote it there (`mem template promote %s %s --to %s`), or change the order in [templates] use in .mem/config.toml", kind, name, winner, template, template, winner, kind, name, winner)
	}
	// Whatever goes wrong from here on, nothing unpublished stays in the clone: every project on this machine
	// syncs from it, and the next promotion would push it along.
	defer func() {
		if err != nil && lib.discard(ctx) != nil {
			os.RemoveAll(lib.Dir)
		}
	}()
	meta := filepath.Join(lib.Dir, template, "template.toml")
	if _, err := os.Stat(meta); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(meta), 0o755); err != nil {
			return res, err
		}
		if err := os.WriteFile(meta, []byte("description = \"\"\n"), 0o644); err != nil {
			return res, err
		}
		res.Lines = append(res.Lines, fmt.Sprintf("Created the template %s in the library. Add a one-line description to %s/template.toml in the library.", template, template))
	}
	dest := lib.ItemPath(template, kind, name)
	if err := s.export(kind, name, dest); err != nil {
		return res, err
	}
	if status, _ := git.Run(ctx, lib.Dir, "status", "--porcelain"); status == "" {
		res.Lines = append(res.Lines, fmt.Sprintf("%s already has this version of %s %s; nothing to push.", template, kind, name))
	} else {
		message := fmt.Sprintf("Promote %s %s from %s", kind, name, p.Config.Name)
		if _, err := git.Run(ctx, lib.Dir, "add", "--all"); err != nil {
			return res, err
		}
		name, _ := git.Run(ctx, p.Root, "config", "user.name")
		email, _ := git.Run(ctx, p.Root, "config", "user.email")
		if _, err := git.Run(ctx, lib.Dir, "-c", "user.name="+name, "-c", "user.email="+email, "commit", "--quiet", "-m", message); err != nil {
			return res, err
		}
		pushCtx, cancel := context.WithTimeout(ctx, git.PushTimeout)
		defer cancel()
		if _, err := git.Run(pushCtx, lib.Dir, "push", "--quiet"); err != nil {
			return res, fmt.Errorf("could not push to the template library %s, so nothing was promoted (%v). Promotion needs write access to that repository: if the network was the problem, try again; if you cannot push there, fork the library and point this project at your fork by setting [templates] source in .mem/config.toml", lib.Source, err)
		}
		res.Lines = append(res.Lines, fmt.Sprintf("Pushed %q to the template library.", message))
	}

	if !slices.Contains(p.Config.Templates.Use, template) {
		p.Config.Templates.Use = append(p.Config.Templates.Use, template)
		s.configChanged = true
		res.Lines = append(res.Lines, fmt.Sprintf("This project now uses %s.", template))
	}
	if kind == Skill {
		if line, created := linkSkill(p.Root, name); line != "" {
			res.Lines = append(res.Lines, line)
		} else if created != "" {
			res.Lines = append(res.Lines, fmt.Sprintf("Linked %s so Claude Code finds the skill in this project too.", created))
			res.changed(created)
		}
	}
	if local := filepath.ToSlash(localPath(kind, name)); local != "" {
		if status, _ := git.Run(ctx, p.Root, "status", "--porcelain", "--", local); status != "" {
			res.changed(local)
		}
	}
	hash, err := hashItem(kind, dest)
	if err != nil {
		return res, err
	}
	s.record(Item{Kind: kind, Name: name, Template: template, Path: dest}, hash)
	return res, s.save()
}

// overriding names the template that provides the item to the project in place of template: the last one that
// [templates] use lists after it and that has the item too. It is "" when template's copy is the one the project gets.
func overriding(lib Library, use []string, template, kind, name string) string {
	i := slices.Index(use, template)
	if i < 0 {
		return ""
	}
	winner := ""
	for _, later := range use[i+1:] {
		if _, err := os.Stat(lib.ItemPath(later, kind, name)); err == nil {
			winner = later
		}
	}
	return winner
}

// localPath is where an item lives in a project.
func localPath(kind, name string) string {
	switch kind {
	case Memory:
		return "AGENTS.md"
	case Skill:
		return SkillPath(name)
	case Runnable:
		return RunnablePath(name)
	default:
		return DocPath(name)
	}
}

// Reset replaces the project's copy of an item with its template's copy and
// records it as in sync. A reset item that was excluded is included again.
func Reset(p *project.Project, lib Library, kind, name string) (Result, error) {
	var res Result
	items, _, err := lib.Items(p.Config.Templates.Use)
	if err != nil {
		return res, err
	}
	key := kind + ":" + name
	i := slices.IndexFunc(items, func(item Item) bool { return item.Key() == key })
	if i < 0 {
		return res, fmt.Errorf("none of this project's templates (%v) provides %s %s", p.Config.Templates.Use, kind, name)
	}
	s, err := load(p)
	if err != nil {
		return res, err
	}
	s.res = &res
	if j := slices.Index(p.Config.Templates.Exclude, key); j >= 0 {
		p.Config.Templates.Exclude = slices.Delete(p.Config.Templates.Exclude, j, j+1)
		s.configChanged = true
	}
	if err := s.install(items[i], true); err != nil {
		return res, err
	}
	hash, err := templateHash(items[i])
	if err != nil {
		return res, err
	}
	s.record(items[i], hash)
	res.Lines = append(res.Lines, fmt.Sprintf("Replaced %s %s with the copy from %s.", kind, name, items[i].Template))
	return res, s.save()
}

func load(p *project.Project) (*state, error) {
	lock, seen, err := readLock(p.Root)
	if err != nil {
		return nil, err
	}
	agents, err := os.ReadFile(filepath.Join(p.Root, "AGENTS.md"))
	if err != nil {
		return nil, err
	}
	return &state{p: p, agents: string(agents), lock: lock, seen: seen, res: &Result{}}, nil
}

// export writes the project's copy of an item to dest in the library.
func (s *state) export(kind, name, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	switch kind {
	case Memory:
		memories, err := agentsmdMemories(s.agents)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, []byte(memories[name]+"\n"), 0o644)
	case Skill:
		if err := os.RemoveAll(dest); err != nil {
			return err
		}
		return copyTree(filepath.Join(s.p.Root, SkillPath(name)), dest, ignoredFiles(s.p.Root, SkillPath(name)))
	default:
		return copyFile(filepath.Join(s.p.Root, localPath(kind, name)), dest)
	}
}

func hashItem(kind, path string) (string, error) {
	return templateHash(Item{Kind: kind, Path: path})
}

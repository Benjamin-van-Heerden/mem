package checkpoint

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/structure"
)

// coveredPath holds the uncommitted changes that were in the checkout when its last checkpoint was made, by file
// with the changed lines. It is local to the checkout, like the changes it describes.
func coveredPath(p project.Project) string {
	return filepath.Join(p.Root, ".mem", "local", "checkpoint_uncommitted.json")
}

// Mark records the uncommitted changes a checkpoint leaves behind, as when another session works in the same
// checkout or a file stays uncommitted on purpose. The log or task note written just now accounts for them, so they
// count as work again only once they grow: without this, they would keep a work log due right after one was written.
func Mark(ctx context.Context, p project.Project) error {
	left := map[string]int{}
	changes, err := structure.Diff(ctx, p.Root, "HEAD")
	if err != nil {
		return err
	}
	for _, c := range changes {
		left[c.Path] = c.Lines
	}
	data, err := json.Marshal(left)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(coveredPath(p)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(coveredPath(p), data, 0o644)
}

// marked reads what Mark recorded, without the files that commits since the checkpoint changed: their uncommitted
// changes are new.
func marked(p project.Project, since []commit) map[string]int {
	left := map[string]int{}
	data, err := os.ReadFile(coveredPath(p))
	if err != nil || json.Unmarshal(data, &left) != nil {
		return nil
	}
	for _, c := range since {
		for _, ch := range c.changes {
			delete(left, ch.file)
		}
	}
	return left
}

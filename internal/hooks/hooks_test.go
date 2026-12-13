package hooks

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Benjamin-van-Heerden/mem/internal/git"
	"github.com/Benjamin-van-Heerden/mem/internal/project"
	"github.com/Benjamin-van-Heerden/mem/internal/release"
)

func testProject(t *testing.T, protect bool) project.Project {
	root := t.TempDir()
	if _, err := git.Run(context.Background(), root, "init", "--quiet", "-b", "dev"); err != nil {
		t.Fatal(err)
	}
	return project.Project{Root: root, Config: project.Config{Git: project.GitConfig{Remote: "origin", Development: "dev", Staging: "test", Production: "main", Protect: protect}}}
}

func TestPrePushBlocksStageBranchesUnlessPromoting(t *testing.T) {
	p := testProject(t, true)
	refs := func(ref string) *strings.Reader {
		return strings.NewReader("refs/heads/dev abc " + ref + " def\n")
	}
	if err := PrePush(context.Background(), p, "origin", "", refs("refs/heads/dev")); err != nil {
		t.Fatalf("push to dev blocked: %v", err)
	}
	if err := PrePush(context.Background(), p, "origin", "", refs("refs/heads/main")); err == nil {
		t.Fatal("push to main allowed")
	}
	t.Setenv(release.PromoteEnv, "1")
	if err := PrePush(context.Background(), p, "origin", "", refs("refs/heads/main")); err != nil {
		t.Fatalf("promotion push blocked: %v", err)
	}
}

func TestSyncKeepsForeignHooksAndRemovesOwnWhenUnprotected(t *testing.T) {
	ctx := context.Background()
	p := testProject(t, true)
	foreign := filepath.Join(p.Root, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(foreign, []byte("#!/bin/sh\nnpx lint-staged\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	lines, err := Sync(ctx, p)
	if err != nil || len(lines) != 3 {
		t.Fatalf("lines=%v err=%v", lines, err)
	}
	if data, _ := os.ReadFile(foreign); !strings.Contains(string(data), "lint-staged") {
		t.Fatal("foreign hook was overwritten")
	}
	p.Config.Git.Protect = false
	if _, err := Sync(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.Root, ".git", "hooks", "pre-push")); !os.IsNotExist(err) {
		t.Fatal("mem pre-push hook not removed")
	}
	if _, err := os.Stat(filepath.Join(p.Root, ".git", "hooks", "post-commit")); err != nil {
		t.Fatal("the post-commit hook was removed with protection; it belongs to every project")
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatal("foreign hook removed")
	}
}

func TestInstalledHookIsInertWithoutAMemThatSupportsHooks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Git runs hooks through its own sh on Windows")
	}
	p := testProject(t, true)
	if _, err := Sync(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	old := "#!/bin/sh\necho \"unknown command\" >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "mem"), []byte(old), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := exec.Command(filepath.Join(p.Root, ".git", "hooks", "pre-commit")).Run(); err != nil {
		t.Fatalf("hook blocked a commit when mem has no hook command: %v", err)
	}
}

func TestProtectionGuardsTheBaseBranchOnlyInASingleBranchProject(t *testing.T) {
	ctx := context.Background()
	p := testProject(t, true)
	p.Config.Git = project.GitConfig{Remote: "origin", Development: "dev", SingleBranch: true, Base: "main", Protect: true}
	toMain := "refs/heads/main abc refs/heads/main def\n"
	if err := PrePush(context.Background(), p, "origin", "", strings.NewReader(toMain)); err == nil || !strings.Contains(err.Error(), "base branch") {
		t.Fatalf("push to the base branch: %v", err)
	}
	if err := PrePush(context.Background(), p, "origin", "", strings.NewReader("refs/heads/dev abc refs/heads/dev def\n")); err != nil {
		t.Fatalf("push to dev blocked: %v", err)
	}
	if err := PreCommit(ctx, p); err != nil {
		t.Fatalf("commit on dev blocked: %v", err)
	}
	if _, err := git.Run(ctx, p.Root, "switch", "--quiet", "-c", "main"); err != nil {
		t.Fatal(err)
	}
	if err := PreCommit(ctx, p); err == nil || !strings.Contains(err.Error(), "switch dev") {
		t.Fatalf("commit on the base branch: %v", err)
	}

	p.Config.Git = project.GitConfig{Remote: "origin", Development: "dev", Staging: "test", Production: "release", Base: "main", Protect: true}
	if err := PreCommit(ctx, p); err != nil {
		t.Fatalf("a staged project's base branch is guarded: %v", err)
	}
	if err := PrePush(context.Background(), p, "origin", "", strings.NewReader(toMain)); err != nil {
		t.Fatalf("a staged project's base branch is guarded on push: %v", err)
	}
}

func TestPrePushGuardsTheSameRepositoryUnderAnotherNameOrByURL(t *testing.T) {
	ctx := context.Background()
	p := testProject(t, true)
	for _, args := range [][]string{{"remote", "add", "origin", "git@example.com:acme/app.git"}, {"remote", "add", "backup", "git@example.com:acme/backup.git"}} {
		if _, err := git.Run(ctx, p.Root, args...); err != nil {
			t.Fatal(err)
		}
	}
	main := func() *strings.Reader { return strings.NewReader("refs/heads/main abc refs/heads/main def\n") }
	for _, push := range [][2]string{{"git@example.com:acme/app.git", "git@example.com:acme/app.git"}, {"second", "git@example.com:acme/app"}} {
		if err := PrePush(ctx, p, push[0], push[1], main()); err == nil {
			t.Fatalf("a push of main to %s as %q was allowed", push[1], push[0])
		}
	}
	if err := PrePush(ctx, p, "backup", "git@example.com:acme/backup.git", main()); err != nil {
		t.Fatalf("a push to another repository was blocked: %v", err)
	}
}

func TestSyncLeavesProtectionHooksInAHooksDirectorySharedWithOtherRepositories(t *testing.T) {
	ctx := context.Background()
	shared := t.TempDir()
	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte("[core]\n\thooksPath = "+filepath.ToSlash(shared)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	if _, err := Sync(ctx, testProject(t, true)); err != nil {
		t.Fatal(err)
	}
	// Another project, without protection, syncs its hooks into the same directory.
	if _, err := Sync(ctx, testProject(t, false)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(shared, "pre-push")); err != nil {
		t.Fatal("the unprotected project removed the hook that protects the other one")
	}
}

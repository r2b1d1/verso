package history

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repository makes a folder with a git repository and returns it.
func repository(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=Tester", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func commit(t *testing.T, dir, name, content, message string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "--", name)
	git(t, dir, "commit", "-q", "-m", message)
}

func TestLogAndShow(t *testing.T) {
	dir := repository(t)
	commit(t, dir, "a.md", "one\r\n", "First")
	commit(t, dir, "b.md", "other\n", "Other file")
	commit(t, dir, "a.md", "two\n", "Second")

	repo := New(dir)
	if !repo.Available() {
		t.Fatal("a repository is not available")
	}
	commits, err := repo.Log("a.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 || commits[0].Subject != "Second" || commits[1].Subject != "First" {
		t.Fatalf("commits = %+v", commits)
	}
	if commits[0].Author != "Tester" || commits[0].Date == "" || len(commits[0].Hash) != 40 {
		t.Fatalf("commit = %+v", commits[0])
	}

	old, err := repo.Show("a.md", commits[1].Hash, 1<<20)
	if err != nil || old != "one\n" {
		t.Fatalf("old version = %q, %v", old, err)
	}
	if _, err := repo.Show("b.md", commits[1].Hash, 1<<20); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a file that was not there yet: %v", err)
	}
}

func TestSubfolderIsRelativeToTheFolder(t *testing.T) {
	dir := repository(t)
	commit(t, dir, "docs/a.md", "deep\n", "Add")
	repo := New(filepath.Join(dir, "docs"))
	commits, err := repo.Log("a.md")
	if err != nil || len(commits) != 1 {
		t.Fatalf("commits = %+v, %v", commits, err)
	}
	got, err := repo.Show("a.md", commits[0].Hash, 1<<20)
	if err != nil || got != "deep\n" {
		t.Fatalf("version = %q, %v", got, err)
	}
}

func TestUntrackedFileHasNoCommits(t *testing.T) {
	dir := repository(t)
	commit(t, dir, "a.md", "x\n", "First")
	repo := New(dir)
	commits, err := repo.Log("new.md")
	if err != nil || len(commits) != 0 {
		t.Fatalf("commits = %+v, %v", commits, err)
	}
}

func TestRevisionsMustBeFullCommitIds(t *testing.T) {
	dir := repository(t)
	commit(t, dir, "a.md", "x\n", "First")
	repo := New(dir)
	for _, rev := range []string{"", "HEAD", "master", "--help", "HEAD~1", "abc123", strings.Repeat("g", 40), strings.Repeat("a", 40) + ":x", "-p"} {
		if _, err := repo.Show("a.md", rev, 1<<20); !errors.Is(err, ErrBadRevision) {
			t.Errorf("Show(%q) = %v, want ErrBadRevision", rev, err)
		}
	}
	// A well-formed id of nothing is just not found.
	if _, err := repo.Show("a.md", strings.Repeat("a", 40), 1<<20); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown commit: %v", err)
	}
}

func TestShowBounds(t *testing.T) {
	dir := repository(t)
	commit(t, dir, "big.md", strings.Repeat("x", 100), "Big")
	commit(t, dir, "bad.md", "\xff\xfe\n", "Not text")
	repo := New(dir)
	big, _ := repo.Log("big.md")
	if _, err := repo.Show("big.md", big[0].Hash, 99); !errors.Is(err, ErrTooLarge) {
		t.Errorf("over the limit: %v", err)
	}
	if _, err := repo.Show("big.md", big[0].Hash, 100); err != nil {
		t.Errorf("at the limit: %v", err)
	}
	bad, _ := repo.Log("bad.md")
	if _, err := repo.Show("bad.md", bad[0].Hash, 1<<20); !errors.Is(err, ErrNotUTF8) {
		t.Errorf("binary: %v", err)
	}
}

func TestNotARepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
	repo := New(t.TempDir())
	if repo.Available() {
		t.Fatal("a plain folder is not a repository")
	}
	if _, err := repo.Log("a.md"); err == nil {
		t.Fatal("Log without a repository must fail")
	}
}

func TestWithoutGit(t *testing.T) {
	var repo *Repo
	if repo.Available() {
		t.Fatal("no git, no history")
	}
	if _, err := repo.Log("a.md"); err == nil {
		t.Fatal("Log without git must fail")
	}
	if _, err := repo.Show("a.md", strings.Repeat("a", 40), 10); err == nil {
		t.Fatal("Show without git must fail")
	}
}

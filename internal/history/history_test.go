package history

import (
	"crypto/sha256"
	"encoding/hex"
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
	for _, rev := range []string{"", "head", "HEAD ", "HEAD~1", "HEAD^", "HEAD:a.md", "master", "--help", "abc123", strings.Repeat("g", 40), strings.Repeat("a", 40) + ":x", "-p"} {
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

func TestStatus(t *testing.T) {
	dir := repository(t)
	commit(t, dir, "kept.md", "same\n", "First")
	commit(t, dir, "changed.md", "one\n", "Second")
	commit(t, dir, "gone.md", "bye\n", "Third")
	commit(t, dir, "sub/deep.md", "one\n", "Fourth")
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("changed.md", "two\n")
	write("sub/deep.md", "two\n")
	write("new.md", "untracked\n")
	write("fresh/inside.md", "untracked, in a new folder\n")
	write("staged.md", "added\n")
	git(t, dir, "add", "--", "staged.md")
	if err := os.Remove(filepath.Join(dir, "gone.md")); err != nil {
		t.Fatal(err)
	}
	write(".gitignore", "ignored.md\n")
	write("ignored.md", "x\n")

	got, err := New(dir).Status()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"changed.md": "M", "sub/deep.md": "M", "new.md": "?", "fresh/inside.md": "?",
		"staged.md": "A", ".gitignore": "?",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for name, mark := range want {
		if got[name] != mark {
			t.Errorf("%s: got %q, want %q (all: %v)", name, got[name], mark, got)
		}
	}
}

func TestStatusOfASubfolderIsRelativeToIt(t *testing.T) {
	dir := repository(t)
	commit(t, dir, "sub/a.md", "one\n", "First")
	commit(t, dir, "top.md", "one\n", "Second")
	os.WriteFile(filepath.Join(dir, "sub", "a.md"), []byte("two\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "top.md"), []byte("two\n"), 0o644)

	got, err := New(filepath.Join(dir, "sub")).Status()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["a.md"] != "M" {
		t.Fatalf("got %v", got)
	}
}

func TestStatusOutsideARepositoryFails(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	if _, err := New(t.TempDir()).Status(); err == nil {
		t.Fatal("a folder outside git has a status")
	}
}

func TestStatusMarks(t *testing.T) {
	for xy, want := range map[string]string{
		"??": "?", "!!": "", " M": "M", "M ": "M", "MM": "M", "A ": "A", "AM": "A", " A": "A",
		" D": "", "D ": "", "AD": "", "UU": "U", "AA": "U", "DD": "U", "DU": "U", "T ": "M",
	} {
		if got := statusMark(xy); got != want {
			t.Errorf("statusMark(%q) = %q, want %q", xy, got, want)
		}
	}
}

func TestStatusStopsAtTooManyFiles(t *testing.T) {
	var b strings.Builder
	for i := range maxMarked + 1 {
		b.WriteString("?? f")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteString(string(rune('a' + i%26)))
		b.WriteString(strings.Repeat("y", i/26))
		b.WriteString(".md\x00")
	}
	if _, err := parseStatus(b.String(), ""); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}

func TestShowHeadIsTheLastCommit(t *testing.T) {
	dir := repository(t)
	repo := New(dir)
	// No commit yet: nothing to show, which is not an error of the request.
	if _, err := repo.Show("a.md", "HEAD", 1<<20); !errors.Is(err, ErrNotFound) {
		t.Fatalf("before any commit: %v", err)
	}
	commit(t, dir, "a.md", "one\n", "First")
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("two, not committed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Show("a.md", "HEAD", 1<<20)
	if err != nil || got != "one\n" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := repo.Show("new.md", "HEAD", 1<<20); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a file not committed: %v", err)
	}
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))

	return hex.EncodeToString(h[:])
}

func TestFindVersionInTheHistory(t *testing.T) {
	dir := repository(t)
	commit(t, dir, "a.md", "one\r\n", "First") // bytes with CRLF: the version is of the bytes
	commit(t, dir, "a.md", "two\n", "Second")
	commit(t, dir, "a.md", "three\n", "Third")
	r := New(dir)

	text, hash, err := r.FindVersion("a.md", sum("one\r\n"), 1<<20)
	if err != nil || text != "one\n" || len(hash) != 40 {
		t.Fatalf("one: %q %q %v", text, hash, err)
	}
	if text, _, err := r.FindVersion("a.md", sum("three\n"), 1<<20); err != nil || text != "three\n" {
		t.Fatalf("newest: %q %v", text, err)
	}
	// A version that was never committed is not found.
	if _, _, err := r.FindVersion("a.md", sum("uncommitted\n"), 1<<20); !errors.Is(err, ErrNotFound) {
		t.Fatalf("uncommitted: %v", err)
	}
	if _, _, err := r.FindVersion("none.md", sum("two\n"), 1<<20); err == nil {
		t.Fatal("found a version of a file git does not know")
	}
}

func TestFindVersionLooksOnlyAtTheNewestCommits(t *testing.T) {
	dir := repository(t)
	commit(t, dir, "a.md", "oldest\n", "Oldest")
	for i := range maxScanned {
		commit(t, dir, "a.md", strings.Repeat("x", i+1)+"\n", "Later")
	}
	if _, _, err := New(dir).FindVersion("a.md", sum("oldest\n"), 1<<20); !errors.Is(err, ErrNotFound) {
		t.Fatalf("looked too far back: %v", err)
	}
}

package history

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// planted returns a shell command that leaves a file named after it in marks.
func planted(marks, name string) string {
	return "touch '" + filepath.ToSlash(filepath.Join(marks, name)) + "'; cat"
}

// ran lists the planted programs that were run.
func ran(t *testing.T, marks string) []string {
	t.Helper()
	entries, err := os.ReadDir(marks)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// stale gives a file another time, so that git has to read it to compare it.
func stale(t *testing.T, path string) {
	t.Helper()
	then := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, then, then); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

// read asks everything this package can of a.md, and returns the marks.
func read(t *testing.T, dir string) map[string]string {
	t.Helper()
	repo := New(dir)
	got, err := repo.Status()
	if err != nil {
		t.Fatal(err)
	}
	commits, err := repo.Log("a.md")
	if err != nil || len(commits) == 0 {
		t.Fatalf("log: %v, %v", commits, err)
	}
	if _, err := repo.Show("a.md", "HEAD", 1<<20); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.FindVersion("a.md", sum("one\n"), 1<<20); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestFiltersAndHooksDoNotRun(t *testing.T) {
	dir := repository(t)
	marks := t.TempDir()
	names := []string{"clean.md", "process.md", "required.md", "included.md", "Case.md", "info.md"}
	for _, name := range append(names, "a.md") {
		commit(t, dir, name, "one\n", "Add "+name)
	}
	git(t, dir, "config", "filter.c.clean", planted(marks, "clean"))
	git(t, dir, "config", "filter.p.process", planted(marks, "process")+"; exit 1")
	git(t, dir, "config", "filter.r.clean", planted(marks, "required"))
	git(t, dir, "config", "filter.r.required", "true")
	git(t, dir, "config", "filter.Dotted.Name.clean", planted(marks, "case"))
	git(t, dir, "config", "filter.info.clean", planted(marks, "info"))
	git(t, dir, "config", "include.path", "more")
	write(t, filepath.Join(dir, ".git", "more"),
		"[filter \"i\"]\n\tclean = \""+planted(marks, "included")+"\"\n")
	write(t, filepath.Join(dir, ".gitattributes"),
		"clean.md filter=c\nprocess.md filter=p\nrequired.md filter=r\nincluded.md filter=i\nCase.md filter=Dotted.Name\n")
	write(t, filepath.Join(dir, ".git", "info", "attributes"), "info.md filter=info\n")
	for _, hook := range []string{"post-index-change", "pre-auto-gc", "reference-transaction"} {
		write(t, filepath.Join(dir, ".git", "hooks", hook), "#!/bin/sh\n"+planted(marks, "hook")+"\n")
	}
	git(t, dir, "config", "core.fsmonitor", planted(marks, "fsmonitor"))
	for _, name := range names {
		stale(t, filepath.Join(dir, name))
	}
	write(t, filepath.Join(dir, "a.md"), "two\n")

	got := read(t, dir)
	if r := ran(t, marks); len(r) != 0 {
		t.Fatalf("programs ran: %v", r)
	}
	// The marks still say what changed, and only that.
	if got["a.md"] != "M" {
		t.Errorf("a.md: %v", got)
	}
	for _, name := range names {
		if got[name] != "" {
			t.Errorf("%s is unchanged but marked: %v", name, got)
		}
	}
}

// -c cannot name a filter with "=" in it, so there is no status of such a folder.
func TestNoStatusWithAFilterThatCannotBeTurnedOff(t *testing.T) {
	dir := repository(t)
	marks := t.TempDir()
	commit(t, dir, "a.md", "one\n", "First")
	write(t, filepath.Join(dir, ".git", "more"), "[filter \"a=b\"]\n\tclean = \""+planted(marks, "clean")+"\"\n")
	git(t, dir, "config", "include.path", "more")
	write(t, filepath.Join(dir, ".gitattributes"), "a.md filter=a=b\n")
	stale(t, filepath.Join(dir, "a.md"))

	if got, err := New(dir).Status(); err == nil {
		t.Errorf("status = %v", got)
	}
	if r := ran(t, marks); len(r) != 0 {
		t.Fatalf("programs ran: %v", r)
	}
}

func TestFiltersOfASubmoduleDoNotRun(t *testing.T) {
	dir := repository(t)
	marks := t.TempDir()
	commit(t, dir, "a.md", "one\n", "First")
	sub := filepath.Join(dir, "sub")
	write(t, filepath.Join(sub, "s.md"), "one\n")
	git(t, sub, "init", "-q")
	git(t, sub, "add", "s.md")
	git(t, sub, "commit", "-q", "-m", "In the submodule")
	git(t, dir, "add", "sub") // a gitlink, as a submodule is
	git(t, dir, "commit", "-q", "-m", "Add the submodule")
	git(t, sub, "config", "filter.s.clean", planted(marks, "submodule"))
	write(t, filepath.Join(sub, ".gitattributes"), "s.md filter=s\n")
	stale(t, filepath.Join(sub, "s.md"))

	read(t, dir)
	if r := ran(t, marks); len(r) != 0 {
		t.Fatalf("programs ran: %v", r)
	}
}

func TestSignaturesAreNotChecked(t *testing.T) {
	dir := repository(t)
	marks := t.TempDir()
	commit(t, dir, "a.md", "one\n", "First")
	// A commit that claims to be signed; nothing has to verify for gpg to run.
	signed := exec.Command("git", "cat-file", "commit", "HEAD")
	signed.Dir = dir
	out, err := signed.Output()
	if err != nil {
		t.Fatal(err)
	}
	head, message, _ := strings.Cut(string(out), "\n\n")
	object := filepath.Join(t.TempDir(), "commit")
	write(t, object, head+"\ngpgsig -----BEGIN PGP SIGNATURE-----\n \n AAAA\n -----END PGP SIGNATURE-----\n\n"+message)
	hash := exec.Command("git", "hash-object", "-t", "commit", "-w", object)
	hash.Dir = dir
	id, err := hash.Output()
	if err != nil {
		t.Fatal(err)
	}
	git(t, dir, "update-ref", "HEAD", strings.TrimSpace(string(id)))
	program := filepath.Join(t.TempDir(), "gpg")
	write(t, program, "#!/bin/sh\n"+planted(marks, "gpg")+"\n")
	git(t, dir, "config", "gpg.program", filepath.ToSlash(program))
	git(t, dir, "config", "log.showSignature", "true")

	read(t, dir)
	if r := ran(t, marks); len(r) != 0 {
		t.Fatalf("programs ran: %v", r)
	}
}

// A partial clone fetches what it is missing, with the command its remote names.
func TestMissingObjectsAreNotFetched(t *testing.T) {
	dir := repository(t)
	marks := t.TempDir()
	commit(t, dir, "a.md", "one\n", "First")
	hash := exec.Command("git", "rev-parse", "HEAD:a.md")
	hash.Dir = dir
	id, err := hash.Output()
	if err != nil {
		t.Fatal(err)
	}
	blob := strings.TrimSpace(string(id))
	if err := os.Remove(filepath.Join(dir, ".git", "objects", blob[:2], blob[2:])); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "config", "core.repositoryFormatVersion", "1")
	git(t, dir, "config", "extensions.partialClone", "origin")
	git(t, dir, "config", "remote.origin.promisor", "true")
	git(t, dir, "config", "remote.origin.url", "ext::sh -c "+strings.ReplaceAll(planted(marks, "fetch")+" </dev/null; exit 1", " ", "% "))
	git(t, dir, "config", "protocol.ext.allow", "always")

	if _, err := New(dir).Show("a.md", "HEAD", 1<<20); err == nil {
		t.Error("showed a file that is not there")
	}
	if r := ran(t, marks); len(r) != 0 {
		t.Fatalf("programs ran: %v", r)
	}
}

func TestNoStatusWithTooManyFilters(t *testing.T) {
	dir := repository(t)
	var config strings.Builder
	for i := range maxFilters + 1 {
		fmt.Fprintf(&config, "[filter \"f%d\"]\n\tclean = cat\n", i)
	}
	write(t, filepath.Join(dir, ".git", "more"), config.String())
	git(t, dir, "config", "include.path", "more")
	if _, err := New(dir).Status(); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}

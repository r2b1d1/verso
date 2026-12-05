// Package history reads the git history of single files by running git. It
// only reads: log and cat-file, with the options that make a repository's own
// configuration unable to run programs.
package history

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// MaxCommits is how many commits of a file are listed.
	MaxCommits = 200
	// timeout bounds every git run.
	timeout = 10 * time.Second
	// maxLog bounds the listing; a commit takes a few hundred bytes.
	maxLog = 1 << 20
	// maxSubject bounds the characters of a subject or an author shown.
	maxSubject = 200
)

var (
	ErrBadRevision = errors.New("not a commit id")
	ErrNotFound    = errors.New("no such file in that commit")
	ErrTooLarge    = errors.New("file too large")
	ErrNotUTF8     = errors.New("file is not valid UTF-8")
)

// A commit id is the full hexadecimal name, never a branch or an expression,
// so nothing the browser sends can be read as an option or a revision range.
var revision = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// Commit is one change of a file.
type Commit struct {
	Hash    string `json:"hash"`
	Date    string `json:"date"` // ISO 8601
	Author  string `json:"author"`
	Subject string `json:"subject"`
}

// Repo runs git in one folder.
type Repo struct {
	git string
	dir string
}

// New returns nil when git is not installed.
func New(dir string) *Repo {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil
	}
	return &Repo{git: git, dir: dir}
}

// Available reports whether the folder is inside a git work tree. It is asked
// each time, so a repository made while mdtap runs is noticed.
func (r *Repo) Available() bool {
	if r == nil {
		return false
	}
	out, err := r.run(256, "rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// Log lists the commits that changed a file, newest first. The name must have
// been checked by the caller. Renames are not followed.
func (r *Repo) Log(name string) ([]Commit, error) {
	if !r.Available() {
		return nil, ErrNotFound
	}
	out, err := r.run(maxLog, "log", "-n", strconv.Itoa(MaxCommits), "-z", "--no-color",
		"--format=%H%x1f%aI%x1f%an%x1f%s", "--", name)
	if err != nil {
		return nil, err
	}
	commits := []Commit{}
	for _, record := range strings.Split(string(out), "\x00") {
		fields := strings.Split(record, "\x1f")
		if len(fields) != 4 || !revision.MatchString(strings.TrimSpace(fields[0])) {
			continue
		}
		commits = append(commits, Commit{
			Hash:    strings.TrimSpace(fields[0]),
			Date:    fields[1],
			Author:  clean(fields[2]),
			Subject: clean(fields[3]),
		})
	}
	return commits, nil
}

// Show returns a file as it was in a commit, with LF line endings and no BOM.
// The name must have been checked by the caller.
func (r *Repo) Show(name, hash string, limit int64) (string, error) {
	if !revision.MatchString(hash) {
		return "", ErrBadRevision
	}
	if !r.Available() {
		return "", ErrNotFound
	}
	// "./" makes the path relative to the folder, not to the repository.
	out, err := r.run(limit, "cat-file", "blob", hash+":./"+name)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(out) {
		return "", ErrNotUTF8
	}
	out = bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF})
	return strings.ReplaceAll(string(out), "\r\n", "\n"), nil
}

func clean(s string) string {
	s = strings.ToValidUTF8(strings.TrimSpace(s), "�")
	if r := []rune(s); len(r) > maxSubject {
		return string(r[:maxSubject]) + "…"
	}
	return s
}

// run executes git and returns at most limit bytes of its output; more is an
// error. Options come first: repository settings cannot start a file system
// monitor or a pager, and nothing writes to the repository.
func (r *Repo) run(limit int64, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	full := append([]string{
		"--no-pager", "--no-optional-locks",
		"-c", "core.fsmonitor=false",
		"-c", "core.pager=cat",
		"-c", "core.quotePath=false",
	}, args...)
	cmd := exec.CommandContext(ctx, r.git, full...)
	cmd.Dir = r.dir
	cmd.Env = environment()
	hide(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	out, readErr := io.ReadAll(io.LimitReader(stdout, limit+1))
	tooLarge := int64(len(out)) > limit
	if tooLarge {
		cancel() // stop git; the rest is not wanted
	}
	io.Copy(io.Discard, stdout)
	waitErr := cmd.Wait()
	switch {
	case tooLarge:
		return nil, ErrTooLarge
	case readErr != nil:
		return nil, readErr
	case waitErr != nil:
		var exit *exec.ExitError
		if errors.As(waitErr, &exit) {
			return nil, ErrNotFound
		}
		return nil, waitErr
	}
	return out, nil
}

// environment is ours without anything that points git elsewhere or makes it
// ask questions.
func environment() []string {
	env := []string{"GIT_TERMINAL_PROMPT=0", "LC_ALL=C"}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(name), "GIT_") || strings.EqualFold(name, "LC_ALL") {
			continue
		}
		env = append(env, kv)
	}
	return env
}

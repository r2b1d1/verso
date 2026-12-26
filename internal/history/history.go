// Package history reads the git history of single files by running git. It
// only reads: log, cat-file, status and config, and keeps a repository's own
// configuration from making git run a program: no hook, file system monitor,
// pager, signature check, fetch of missing objects, or filter.
package history

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	// statusTimeout bounds a status, which can be slow in a big repository.
	statusTimeout = 3 * time.Second
	// maxStatus bounds the output of a status, and maxMarked the files it reports.
	maxStatus = 1 << 20
	maxMarked = 5000
	// maxFilters bounds the filters a status turns off.
	maxFilters = 100
	// maxSubject bounds the characters of a subject or an author shown.
	maxSubject = 200
)

var (
	ErrBadRevision = errors.New("not a commit id")
	ErrNotFound    = errors.New("no such file in that commit")
	ErrTooLarge    = errors.New("file too large")
	ErrNotUTF8     = errors.New("file is not valid UTF-8")
)

// A commit id is the full hexadecimal name, or exactly HEAD (the last commit,
// to compare the file on disk with); never another branch or an expression,
// so nothing the browser sends can be read as an option or a revision range.
var revision = regexp.MustCompile(`^(HEAD|[0-9a-f]{40}|[0-9a-f]{64})$`)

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
// each time, so a repository made while verso runs is noticed.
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
	out, err := r.run(maxLog, "log", "-n", strconv.Itoa(MaxCommits), "-z", "--no-color", "--no-show-signature",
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
	out, err := r.raw(name, hash, limit)
	if err != nil {
		return "", err
	}
	return normalize(out)
}

// raw returns the bytes of a file as they were in a commit.
func (r *Repo) raw(name, hash string, limit int64) ([]byte, error) {
	if !revision.MatchString(hash) {
		return nil, ErrBadRevision
	}
	if !r.Available() {
		return nil, ErrNotFound
	}
	// "./" makes the path relative to the folder, not to the repository.
	return r.run(limit, "cat-file", "blob", hash+":./"+name)
}

func normalize(out []byte) (string, error) {
	if !utf8.Valid(out) {
		return "", ErrNotUTF8
	}
	out = bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF})
	return strings.ReplaceAll(string(out), "\r\n", "\n"), nil
}

// maxScanned is how many of the newest commits of a file FindVersion looks at.
const maxScanned = 30

// FindVersion looks for the version of a file (the SHA-256 of its bytes, as the
// editor reports it) among the newest commits that changed it, and returns the
// text and the commit. ErrNotFound when no scanned commit has it.
func (r *Repo) FindVersion(name, version string, limit int64) (string, string, error) {
	commits, err := r.Log(name)
	if err != nil {
		return "", "", err
	}
	for _, c := range commits[:min(len(commits), maxScanned)] {
		out, err := r.raw(name, c.Hash, limit)
		if err != nil {
			continue // deleted in that commit, too large, ...
		}
		sum := sha256.Sum256(out)
		if hex.EncodeToString(sum[:]) != version {
			continue
		}
		text, err := normalize(out)
		if err != nil {
			return "", "", err
		}
		return text, c.Hash, nil
	}
	return "", "", ErrNotFound
}

// Status says which files below the folder differ from the last commit, by
// path relative to the folder: "M" modified, "A" added (staged), "?" not
// tracked, "U" in conflict. Files deleted from the work tree are left out, and
// so are ignored files and what is inside submodules. No filter is run, so a
// file that only a filter would show as unchanged (Git LFS) can be marked. It
// gives up with an error when git is slow, the answer is too long (a partial
// answer would show stale marks) or a filter cannot be turned off.
func (r *Repo) Status() (map[string]string, error) {
	if r == nil {
		return nil, ErrNotFound
	}
	prefix, err := r.run(1024, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	options, err := r.withoutFilters()
	if err != nil {
		return nil, err
	}
	// git would run a status of its own in a submodule, with that one's filters.
	// "--" and "." keep the answer to the folder; paths come relative to the repository root.
	out, err := r.runWithin(statusTimeout, maxStatus, append(options, "status", "--porcelain=v1", "-z", "--no-renames",
		"--untracked-files=all", "--ignore-submodules=all", "--", ".")...)
	if err != nil {
		return nil, err
	}
	return parseStatus(string(out), strings.TrimSpace(string(prefix)))
}

// withoutFilters returns the options that turn off every filter git knows here:
// status runs a file's clean or process filter to compare it. Those of the user's
// own configuration go too, as their programs can read the repository's (git-lfs
// runs the extensions named there).
func (r *Repo) withoutFilters() ([]string, error) {
	out, err := r.run(maxStatus, "config", "--includes", "--list", "--name-only", "-z")
	if err != nil {
		return nil, err
	}
	options := []string{}
	seen := map[string]bool{}
	for _, key := range strings.Split(string(out), "\x00") {
		rest, ok := strings.CutPrefix(key, "filter.")
		dot := strings.LastIndexByte(rest, '.')
		if !ok || dot < 0 || seen[rest[:dot]] {
			continue
		}
		name := rest[:dot]
		// "-c" ends the key at the first "=", and Windows would change a name
		// that is not UTF-8: either way another filter would be turned off.
		if strings.Contains(name, "=") || !utf8.ValidString(name) {
			return nil, errors.New("a git filter cannot be turned off")
		}
		if len(seen) >= maxFilters {
			return nil, ErrTooLarge
		}
		seen[name] = true
		filter := "filter." + name
		options = append(options, "-c", filter+".clean=", "-c", filter+".process=", "-c", filter+".required=false")
	}
	return options, nil
}

// parseStatus reads "XY path" records separated by NUL.
func parseStatus(out, prefix string) (map[string]string, error) {
	files := map[string]string{}
	for _, record := range strings.Split(out, "\x00") {
		if len(record) < 4 || record[2] != ' ' {
			continue
		}
		mark := statusMark(record[:2])
		path, ok := strings.CutPrefix(record[3:], prefix)
		if mark == "" || !ok || !utf8.ValidString(path) {
			continue
		}
		if len(files) >= maxMarked {
			return nil, ErrTooLarge
		}
		files[path] = mark
	}
	return files, nil
}

// statusMark is the one letter shown for the two-letter state of a file.
func statusMark(xy string) string {
	switch {
	case xy == "??":
		return "?"
	case xy == "!!":
		return ""
	case strings.ContainsRune(xy, 'U') || xy == "AA" || xy == "DD":
		return "U"
	case strings.ContainsRune(xy, 'D'):
		return "" // deleted: nothing in the work tree to show
	case strings.ContainsRune(xy, 'A'):
		return "A"
	case strings.ContainsAny(xy, "MTRC"):
		return "M"
	}
	return ""
}

func clean(s string) string {
	s = strings.ToValidUTF8(strings.TrimSpace(s), "�")
	if r := []rune(s); len(r) > maxSubject {
		return string(r[:maxSubject]) + "…"
	}
	return s
}

// run executes git and returns at most limit bytes of its output; more is an
// error. Options come first: repository settings cannot start a hook, a file
// system monitor or a pager, and nothing writes to the repository.
func (r *Repo) run(limit int64, args ...string) ([]byte, error) {
	return r.runWithin(timeout, limit, args...)
}

func (r *Repo) runWithin(within time.Duration, limit int64, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()

	full := append([]string{
		"--no-pager", "--no-optional-locks",
		"-c", "core.hooksPath=" + os.DevNull,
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
// ask questions, and with no way to fetch: a partial clone would run the
// command its remote names to get a missing object.
func environment() []string {
	env := []string{"GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "LC_ALL=C"}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(name), "GIT_") || strings.EqualFold(name, "LC_ALL") {
			continue
		}
		env = append(env, kv)
	}
	return env
}

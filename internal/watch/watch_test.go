package watch

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func config(dir string) Config {
	return Config{
		Dir: dir,
		Document: func(rel string) bool {
			for _, part := range strings.Split(rel, "/") {
				if strings.HasPrefix(part, ".") {
					return false
				}
			}
			return strings.HasSuffix(rel, ".md")
		},
		SkipDir: func(name string) bool { return strings.HasPrefix(name, ".") },
		batch:   30 * time.Millisecond,
		poll:    40 * time.Millisecond,
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// next waits for a report.
func next(t *testing.T, s *Subscription) Change {
	t.Helper()
	select {
	case <-s.C():
		return s.Take()
	case <-time.After(3 * time.Second):
		t.Fatal("no report")
		return Change{}
	}
}

// quiet fails when a report comes within a short while.
func quiet(t *testing.T, s *Subscription) {
	t.Helper()
	select {
	case <-s.C():
		t.Fatalf("unexpected report %+v", s.Take())
	case <-time.After(300 * time.Millisecond):
	}
}

// both runs a test with the system watcher and with the poll.
func both(t *testing.T, test func(t *testing.T, c Config)) {
	for _, polled := range []bool{false, true} {
		name := "watch"
		if polled {
			name = "poll"
		}
		t.Run(name, func(t *testing.T) {
			c := config(t.TempDir())
			c.noNotify = polled
			test(t, c)
		})
	}
}

func subscribe(t *testing.T, c Config) (*Watcher, *Subscription) {
	t.Helper()
	w := New(c)
	t.Cleanup(w.Close)
	s, err := w.Subscribe()
	if err != nil {
		t.Fatal(err)
	}
	return w, s
}

func TestReportsAddChangeRemove(t *testing.T) {
	both(t, func(t *testing.T, c Config) {
		write(t, filepath.Join(c.Dir, "a.md"), "one")
		_, s := subscribe(t, c)

		write(t, filepath.Join(c.Dir, "b.md"), "new")
		if got := next(t, s); !slices.Equal(got.Paths, []string{"b.md"}) || got.All {
			t.Fatalf("added: %+v", got)
		}
		// A different size, so the poll sees it even within one clock tick.
		write(t, filepath.Join(c.Dir, "a.md"), "one, changed")
		if got := next(t, s); !slices.Equal(got.Paths, []string{"a.md"}) {
			t.Fatalf("changed: %+v", got)
		}
		if err := os.Remove(filepath.Join(c.Dir, "a.md")); err != nil {
			t.Fatal(err)
		}
		if got := next(t, s); !slices.Equal(got.Paths, []string{"a.md"}) {
			t.Fatalf("removed: %+v", got)
		}
	})
}

func TestIgnoresWhatIsNotListed(t *testing.T) {
	both(t, func(t *testing.T, c Config) {
		write(t, filepath.Join(c.Dir, ".git", "x.md"), "1")
		_, s := subscribe(t, c)
		write(t, filepath.Join(c.Dir, "notes.txt"), "text")
		write(t, filepath.Join(c.Dir, ".git", "x.md"), "changed, bigger")
		write(t, filepath.Join(c.Dir, ".hidden", "y.md"), "new")
		quiet(t, s)
	})
}

func TestBurstIsOneReport(t *testing.T) {
	both(t, func(t *testing.T, c Config) {
		_, s := subscribe(t, c)
		for _, name := range []string{"c.md", "a.md", "b.md"} {
			write(t, filepath.Join(c.Dir, name), name)
		}
		var all []string
		deadline := time.After(3 * time.Second)
		for len(all) < 3 {
			select {
			case <-s.C():
				all = append(all, s.Take().Paths...)
			case <-deadline:
				t.Fatalf("got %v", all)
			}
		}
		slices.Sort(all)
		if !slices.Equal(all, []string{"a.md", "b.md", "c.md"}) {
			t.Fatalf("got %v", all)
		}
	})
}

func TestNewFolderIsWatched(t *testing.T) {
	both(t, func(t *testing.T, c Config) {
		_, s := subscribe(t, c)
		write(t, filepath.Join(c.Dir, "sub", "deep", "d.md"), "x")
		next(t, s) // the folder came: look at the tree (or the file itself)
		for len(s.notify) > 0 {
			<-s.notify
		}
		s.Take()
		write(t, filepath.Join(c.Dir, "sub", "deep", "d.md"), "x, changed")
		if got := next(t, s); !slices.Contains(got.Paths, "sub/deep/d.md") {
			t.Fatalf("got %+v", got)
		}
	})
}

func TestRemovedFolderSaysEverything(t *testing.T) {
	c := config(t.TempDir())
	write(t, filepath.Join(c.Dir, "sub", "d.md"), "x")
	_, s := subscribe(t, c)
	if err := os.RemoveAll(filepath.Join(c.Dir, "sub")); err != nil {
		t.Fatal(err)
	}
	if got := next(t, s); !got.All {
		t.Fatalf("got %+v", got)
	}
}

func TestLinkedFolderIsNotFollowed(t *testing.T) {
	c := config(t.TempDir())
	outside := t.TempDir()
	write(t, filepath.Join(outside, "o.md"), "x")
	if err := os.Symlink(outside, filepath.Join(c.Dir, "link")); err != nil {
		t.Skip("no symbolic links here")
	}
	both(t, func(t *testing.T, c2 Config) {
		c2.Dir = c.Dir
		_, s := subscribe(t, c2)
		write(t, filepath.Join(outside, "o.md"), "changed, bigger")
		quiet(t, s)
	})
}

func TestTooManyListeners(t *testing.T) {
	w := New(config(t.TempDir()))
	defer w.Close()
	for range maxListeners {
		if _, err := w.Subscribe(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.Subscribe(); err != ErrBusy {
		t.Fatalf("got %v", err)
	}
}

func TestNothingRunsWithoutListeners(t *testing.T) {
	w := New(config(t.TempDir()))
	defer w.Close()
	if w.Mode() != "" {
		t.Fatalf("mode %q before anyone listens", w.Mode())
	}
	s, err := w.Subscribe()
	if err != nil {
		t.Fatal(err)
	}
	if w.Mode() != "watch" {
		t.Fatalf("mode %q", w.Mode())
	}
	s.Close()
	if w.Mode() != "" || w.run != nil {
		t.Fatal("still running after the last listener left")
	}
	select {
	case <-s.Done():
	default:
		t.Fatal("the work did not stop")
	}
}

func TestCloseEndsListeners(t *testing.T) {
	w := New(config(t.TempDir()))
	s, err := w.Subscribe()
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	select {
	case <-s.Done():
	case <-time.After(time.Second):
		t.Fatal("listener not ended")
	}
	if _, err := w.Subscribe(); err != ErrClosed {
		t.Fatalf("got %v", err)
	}
}

func TestManyPathsSayEverything(t *testing.T) {
	var p pending
	for i := range maxPaths + 1 {
		p.add(string(rune('a'+i%26)) + string(rune('0'+i/26%10)) + string(rune('A'+i/260)) + ".md")
	}
	if got := p.take(); !got.All || len(got.Paths) != 0 {
		t.Fatalf("got %d paths, all=%v", len(got.Paths), got.All)
	}
}

func TestUnwatchableFolderFallsBackToPolling(t *testing.T) {
	c := config(t.TempDir())
	w := New(c)
	defer w.Close()
	s, err := w.Subscribe()
	if err != nil {
		t.Fatal(err)
	}
	w.run.startPoll() // what a failed Add does
	if w.Mode() != "poll" {
		t.Fatalf("mode %q", w.Mode())
	}
	write(t, filepath.Join(c.Dir, "a.md"), "x")
	next(t, s)
}

// logs collects what the watcher says.
type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *logs) all() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

func TestSaysWhatItDoes(t *testing.T) {
	var l logs
	c := config(t.TempDir())
	c.Log = l.logf
	write(t, filepath.Join(c.Dir, "sub", "x.md"), "x")
	w, s := subscribe(t, c)
	if got := l.all(); !strings.Contains(got, "watching "+c.Dir+" with system notifications (2 folders)") {
		t.Fatalf("start not said:\n%s", got)
	}
	write(t, filepath.Join(c.Dir, "a.md"), "new")
	next(t, s)
	if got := l.all(); !strings.Contains(got, "changed: a.md (told 1 listening)") {
		t.Fatalf("change not said:\n%s", got)
	}
	s.Close()
	if got := l.all(); !strings.Contains(got, "stopped watching "+c.Dir+": no page is listening") {
		t.Fatalf("stop not said:\n%s", got)
	}
	_ = w
}

func TestSaysWhyItLooksInsteadOfWatching(t *testing.T) {
	var l logs
	c := config(t.TempDir())
	c.Log = l.logf
	c.noNotify = true
	subscribe(t, c)
	if got := l.all(); !strings.Contains(got, "by looking every 40ms, as system notifications are not usable: switched off") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestDescribe(t *testing.T) {
	for _, tc := range []struct {
		in   Change
		want string
	}{
		{Change{Paths: []string{"a.md"}}, "a.md"},
		{Change{Paths: []string{"a.md", "b.md", "c.md", "d.md", "e.md", "f.md", "g.md"}}, "a.md, b.md, c.md, d.md, e.md and 2 more"},
		{Change{All: true}, "changes in the folders (everything is looked at again)"},
	} {
		if got := describe(tc.in); got != tc.want {
			t.Errorf("describe(%+v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

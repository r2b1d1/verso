// Package watch tells when the documents of a folder change on disk.
//
// It reports paths only, never content. Nothing runs while nobody listens: the
// first listener starts the operating system's file watcher (or, where that
// is not possible, a slow poll) and the last one to leave stops it.
package watch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	defaultBatch = 300 * time.Millisecond // writes this close together are one report
	defaultPoll  = 2 * time.Second

	maxDirs        = 4096 // watched folders; more falls back to polling
	maxPaths       = 500  // paths in one report; more says "everything"
	maxListeners   = 16
	maxPollFiles   = 5000
	maxPollEntries = 100_000
)

var (
	// ErrBusy means there are already as many listeners as allowed.
	ErrBusy = errors.New("too many listeners")
	// ErrClosed means the watcher was closed.
	ErrClosed = errors.New("watcher closed")
)

// Config says what to watch.
type Config struct {
	Dir string
	// Document tells whether a slash-separated path, relative to Dir, is a
	// file to report. It must refuse paths that pass through a skipped folder.
	Document func(rel string) bool
	// SkipDir tells whether a folder is left out, with all it holds.
	SkipDir func(name string) bool

	// Log, if set, is told what the watcher does: how it watches, what it
	// reports, and what goes wrong. It gets file names, never content.
	Log func(format string, args ...any)

	batch, poll time.Duration // zero means the default; tests shorten them
	noNotify    bool          // tests: pretend the system watcher is unavailable
}

// Change is one report: the documents that changed, or everything may have.
type Change struct {
	Paths []string `json:"paths,omitempty"`
	All   bool     `json:"all,omitempty"` // refetch the tree: folders came or went, or reports were lost
}

// Watcher shares one file watcher between its listeners.
type Watcher struct {
	cfg Config

	mu     sync.Mutex
	subs   map[*Subscription]struct{}
	run    *run // nil while nobody listens
	closed bool
}

func (w *Watcher) logf(format string, args ...any) {
	if w.cfg.Log != nil {
		w.cfg.Log(format, args...)
	}
}

// Listeners is how many pages listen now.
func (w *Watcher) Listeners() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.subs)
}

// describe says what a report holds, in a line.
func describe(c Change) string {
	if c.All {
		return "changes in the folders (everything is looked at again)"
	}
	const shown = 5
	names := c.Paths
	more := ""
	if len(names) > shown {
		more = fmt.Sprintf(" and %d more", len(names)-shown)
		names = names[:shown]
	}
	return strings.Join(names, ", ") + more
}

// New returns a watcher. It starts nothing until the first Subscribe.
func New(cfg Config) *Watcher {
	if cfg.batch == 0 {
		cfg.batch = defaultBatch
	}
	if cfg.poll == 0 {
		cfg.poll = defaultPoll
	}
	return &Watcher{cfg: cfg, subs: map[*Subscription]struct{}{}}
}

// Subscribe starts listening. The caller must Close the subscription.
func (w *Watcher) Subscribe() (*Subscription, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil, ErrClosed
	}
	if len(w.subs) >= maxListeners {
		return nil, ErrBusy
	}
	if w.run == nil {
		w.run = w.start()
	}
	s := &Subscription{notify: make(chan struct{}, 1), done: w.run.done}
	s.close = func() { w.leave(s) }
	w.subs[s] = struct{}{}
	return s, nil
}

// Close stops everything and ends all subscriptions.
func (w *Watcher) Close() {
	w.mu.Lock()
	w.closed = true
	r := w.run
	w.run = nil
	w.subs = map[*Subscription]struct{}{}
	w.mu.Unlock()
	if r != nil {
		r.stop()
		w.logf("stopped watching %s: verso is stopping", w.cfg.Dir)
	}
}

// Mode is "watch" while the system watcher serves the listeners, "poll"
// while a slow poll does, and "" while nobody listens.
func (w *Watcher) Mode() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch {
	case w.run == nil:
		return ""
	case w.run.polling.Load():
		return "poll"
	}
	return "watch"
}

func (w *Watcher) publish(c Change) {
	if c.empty() {
		return
	}
	w.mu.Lock()
	n := len(w.subs)
	for s := range w.subs {
		s.add(c)
	}
	w.mu.Unlock()
	w.logf("changed: %s (told %d listening)", describe(c), n)
}

// leave removes s and, when it was the last, stops the work.
func (w *Watcher) leave(s *Subscription) {
	w.mu.Lock()
	delete(w.subs, s)
	var r *run
	if len(w.subs) == 0 {
		r, w.run = w.run, nil
	}
	w.mu.Unlock()
	if r != nil {
		r.stop()
		w.logf("stopped watching %s: no page is listening", w.cfg.Dir)
	}
}

// Subscription is one listener.
type Subscription struct {
	close  func()
	notify chan struct{} // has a value when there is something to Take
	done   <-chan struct{}

	mu      sync.Mutex
	pending pending
}

// C has a value when there is a change to Take.
func (s *Subscription) C() <-chan struct{} { return s.notify }

// Done is closed when the watcher stops serving this listener.
func (s *Subscription) Done() <-chan struct{} { return s.done }

// Take returns what changed since the last Take.
func (s *Subscription) Take() Change {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pending.take()
}

// Close stops listening.
func (s *Subscription) Close() { s.close() }

// Join listens to several watchers as one. The paths of each are reported
// below its key, as "key/path". It is done when any of them is, so that the
// listener starts over.
func Join(parts map[string]*Watcher) (*Subscription, error) {
	done, stop := make(chan struct{}), make(chan struct{})
	joined := &Subscription{notify: make(chan struct{}, 1), done: done}
	var subs []*Subscription
	var wg sync.WaitGroup
	var end, closing sync.Once
	joined.close = func() {
		closing.Do(func() {
			close(stop)
			wg.Wait()
			for _, s := range subs {
				s.Close()
			}
		})
	}
	for key, w := range parts {
		s, err := w.Subscribe()
		if err != nil {
			joined.Close()
			return nil, err
		}
		subs = append(subs, s)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				case <-s.Done():
					end.Do(func() { close(done) })
					return
				case <-s.C():
					c := s.Take()
					for i := range c.Paths {
						c.Paths[i] = key + "/" + c.Paths[i]
					}
					joined.add(c)
				}
			}
		}()
	}
	return joined, nil
}

func (s *Subscription) add(c Change) {
	s.mu.Lock()
	s.pending.merge(c)
	s.mu.Unlock()
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

func (c Change) empty() bool { return !c.All && len(c.Paths) == 0 }

// pending collects paths between two reports, with a bounded size.
type pending struct {
	all   bool
	paths map[string]struct{}
}

func (p *pending) empty() bool { return !p.all && len(p.paths) == 0 }

func (p *pending) addAll() {
	p.all = true
	p.paths = nil
}

func (p *pending) add(rel string) {
	if p.all {
		return
	}
	if p.paths == nil {
		p.paths = map[string]struct{}{}
	}
	p.paths[rel] = struct{}{}
	if len(p.paths) > maxPaths {
		p.addAll()
	}
}

func (p *pending) merge(c Change) {
	if c.All {
		p.addAll()
	}
	for _, rel := range c.Paths {
		p.add(rel)
	}
}

func (p *pending) take() Change {
	c := Change{All: p.all}
	for rel := range p.paths {
		c.Paths = append(c.Paths, rel)
	}
	slices.Sort(c.Paths)
	*p = pending{}
	return c
}

// run is the work done while somebody listens.
type run struct {
	w       *Watcher
	fs      *fsnotify.Watcher // nil when only polling
	dirs    map[string]bool   // watched folders, relative; used by the loop only
	polling atomic.Bool
	done    chan struct{}
	wg      sync.WaitGroup
	once    sync.Once
}

func (w *Watcher) start() *run {
	r := &run{w: w, done: make(chan struct{}), dirs: map[string]bool{}}
	why := "switched off"
	if !w.cfg.noNotify {
		fw, err := fsnotify.NewWatcher()
		if err != nil {
			why = err.Error()
		} else {
			r.fs = fw
			var p pending
			if err := r.addTree(w.cfg.Dir, ".", &p); err != nil {
				why = err.Error()
				r.drop()
			}
		}
	}
	if r.fs == nil {
		w.logf("watching %s by looking every %s, as system notifications are not usable: %s", w.cfg.Dir, w.cfg.poll, why)
		r.startPoll()
		return r
	}
	w.logf("watching %s with system notifications (%d folders)", w.cfg.Dir, len(r.dirs))
	r.wg.Add(1)
	go r.watch()
	return r
}

func (r *run) stop() {
	r.once.Do(func() {
		close(r.done)
		r.wg.Wait()
		r.drop()
	})
}

// drop gives up the system watcher and with it every watched folder.
func (r *run) drop() {
	if r.fs != nil {
		r.fs.Close()
		r.fs = nil
	}
	r.dirs = map[string]bool{}
}

func (r *run) startPoll() {
	if r.polling.Swap(true) {
		return
	}
	// The baseline is taken now, so a change right after Subscribe is seen.
	base := r.snapshot()
	r.wg.Add(1)
	go r.poll(base)
}

// join keeps the relative path of a child folder; "." is the root.
func join(rel, name string) string {
	if rel == "." {
		return name
	}
	return rel + "/" + name
}

// addTree watches abs and the folders below it, and adds the documents it
// finds to p. Links are not followed, so nothing outside the folder is read.
func (r *run) addTree(abs, rel string, p *pending) error {
	if len(r.dirs) >= maxDirs {
		return errors.New("too many folders to watch")
	}
	// Watch first, then list: a file created in between is seen either way.
	if err := r.fs.Add(abs); err != nil {
		return err
	}
	r.dirs[rel] = true
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil // gone again: its parent reports that
	}
	for _, e := range entries {
		child := join(rel, e.Name())
		switch {
		case e.IsDir():
			if r.w.cfg.SkipDir(e.Name()) {
				continue
			}
			if err := r.addTree(filepath.Join(abs, e.Name()), child, p); err != nil {
				return err
			}
		case e.Type().IsRegular() && r.w.cfg.Document(child) && p != nil:
			p.add(child)
		}
	}
	return nil
}

// watch turns system events into batched reports.
func (r *run) watch() {
	defer r.wg.Done()
	var (
		p     pending
		timer = time.NewTimer(time.Hour)
		armed bool
	)
	defer timer.Stop()
	timer.Stop()
	for {
		select {
		case <-r.done:
			return
		case ev, ok := <-r.fs.Events:
			if !ok {
				return
			}
			r.handle(ev, &p)
		case err, ok := <-r.fs.Errors:
			if !ok {
				return
			}
			// An overflow loses events: say so, and tell everyone to look again.
			r.w.logf("system notifications reported a problem: %v; every page looks at everything again", err)
			p.addAll()
		case <-timer.C:
			armed = false
			r.w.publish(p.take())
		}
		if !armed && !p.empty() {
			timer.Reset(r.w.cfg.batch)
			armed = true
		}
	}
}

func (r *run) handle(ev fsnotify.Event, p *pending) {
	rel, err := filepath.Rel(r.w.cfg.Dir, ev.Name)
	if err != nil || rel == "." {
		return
	}
	rel = filepath.ToSlash(rel)
	if ev.Has(fsnotify.Create) {
		if info, err := os.Lstat(ev.Name); err == nil && info.IsDir() {
			if !r.w.cfg.SkipDir(info.Name()) {
				if err := r.addTree(ev.Name, rel, p); err != nil {
					// A folder could not be watched: look at the folder as well.
					r.w.logf("cannot watch the new folder %s: %v; also looking every %s", rel, err, r.w.cfg.poll)
					r.startPoll()
				}
				p.addAll()
			}
			return
		}
	}
	if ev.Has(fsnotify.Remove|fsnotify.Rename) && r.dirs[rel] {
		for dir := range r.dirs {
			if dir == rel || strings.HasPrefix(dir, rel+"/") {
				delete(r.dirs, dir)
			}
		}
		p.addAll()
		return
	}
	if ev.Op == fsnotify.Chmod {
		return
	}
	if r.w.cfg.Document(rel) {
		p.add(rel)
	}
}

type stamp struct {
	size int64
	mod  int64
}

// poll compares the folder with itself a little later; it only runs with
// listeners, and walks at most a fixed number of entries.
func (r *run) poll(prev map[string]stamp) {
	defer r.wg.Done()
	t := time.NewTicker(r.w.cfg.poll)
	defer t.Stop()
	for {
		select {
		case <-r.done:
			return
		case <-t.C:
		}
		cur := r.snapshot()
		var p pending
		for rel, s := range cur {
			if old, ok := prev[rel]; !ok || old != s {
				p.add(rel)
			}
		}
		for rel := range prev {
			if _, ok := cur[rel]; !ok {
				p.add(rel)
			}
		}
		r.w.publish(p.take())
		prev = cur
	}
}

func (r *run) snapshot() map[string]stamp {
	out := map[string]stamp{}
	entries := maxPollEntries
	var walk func(abs, rel string)
	walk = func(abs, rel string) {
		list, err := os.ReadDir(abs)
		if err != nil {
			return
		}
		for _, e := range list {
			if entries == 0 || len(out) >= maxPollFiles {
				return
			}
			entries--
			child := join(rel, e.Name())
			switch {
			case e.IsDir():
				if !r.w.cfg.SkipDir(e.Name()) {
					walk(filepath.Join(abs, e.Name()), child)
				}
			case e.Type().IsRegular() && r.w.cfg.Document(child):
				if info, err := e.Info(); err == nil {
					out[child] = stamp{info.Size(), info.ModTime().UnixNano()}
				}
			}
		}
	}
	walk(r.w.cfg.Dir, ".")
	return out
}

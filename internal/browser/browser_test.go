package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// script writes a program that stands in for a browser.
func script(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	file := filepath.Join(t.TempDir(), "chromium")
	if err := os.WriteFile(file, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestFind(t *testing.T) {
	fake := script(t, "exit 0")
	t.Setenv("PATH", filepath.Dir(fake))
	if got, err := Find(""); err != nil || got != fake {
		t.Errorf("on PATH: %q %v", got, err)
	}
	if got, err := Find(fake); err != nil || got != fake {
		t.Errorf("given: %q %v", got, err)
	}
	if _, err := Find(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a missing program was accepted")
	}
	if runtime.GOOS == "linux" {
		t.Setenv("PATH", t.TempDir())
		if _, err := Find(""); !errors.Is(err, ErrNotFound) {
			t.Errorf("none installed: %v", err)
		}
	}
}

func TestArgsKeepTheBrowserOffTheNetwork(t *testing.T) {
	args := Args("/tmp/p", "http://127.0.0.1:1/draw.html#code=x")
	for _, want := range []string{"--headless=new", "--user-data-dir=/tmp/p", "--proxy-server=http://127.0.0.1:9", "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1", "--disable-extensions"} {
		if !slices.Contains(args, want) {
			t.Errorf("missing %s", want)
		}
	}
	if args[len(args)-1] != "http://127.0.0.1:1/draw.html#code=x" {
		t.Errorf("the page is not last: %q", args)
	}
	for _, arg := range args {
		if strings.Contains(arg, "no-sandbox") || strings.Contains(arg, "remote-debugging") {
			t.Errorf("unsafe option %s", arg)
		}
	}
}

func TestRun(t *testing.T) {
	failing := script(t, `echo "cannot open display" >&2; exit 3`)
	if err := Run(context.Background(), failing, "http://127.0.0.1:1/"); err == nil || !strings.Contains(err.Error(), "cannot open display") {
		t.Errorf("a failing browser: %v", err)
	}
	// The profile is the browser's own, and removed after.
	record := filepath.Join(t.TempDir(), "profile")
	waiting := script(t, `for a; do case "$a" in --user-data-dir=*) echo "${a#--user-data-dir=}" > `+record+`;; esac; done; exec sleep 30`)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := Run(ctx, waiting, "http://127.0.0.1:1/"); err != nil {
		t.Errorf("stopped by verso: %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("the browser was not stopped")
	}
	profile, _ := os.ReadFile(record)
	if p := strings.TrimSpace(string(profile)); p == "" {
		t.Error("no profile given")
	} else if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("profile %s left behind: %v", p, err)
	}
}

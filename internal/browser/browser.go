// Package browser finds an installed Chrome, Chromium or Edge and runs it
// headless on one page, so that mdtap can draw diagrams without the app.
package browser

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ErrNotFound means that no browser mdtap can use is installed.
var ErrNotFound = errors.New("no Chrome, Chromium or Edge found")

// names are the programs looked for on PATH, in order.
var names = []string{
	"google-chrome", "google-chrome-stable", "chromium", "chromium-browser",
	"microsoft-edge", "microsoft-edge-stable", "chrome", "msedge",
}

// places are where browsers are installed outside PATH.
func places() []string {
	switch runtime.GOOS {
	case "windows":
		var found []string
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
			if root == "" {
				continue
			}
			found = append(found,
				filepath.Join(root, `Google\Chrome\Application\chrome.exe`),
				filepath.Join(root, `Microsoft\Edge\Application\msedge.exe`),
				filepath.Join(root, `Chromium\Application\chrome.exe`))
		}
		return found
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
	}
	return nil
}

// Find returns the browser to use: the program given, else the first one
// installed.
func Find(given string) (string, error) {
	if given != "" {
		program, err := exec.LookPath(given)
		if err != nil {
			return "", fmt.Errorf("cannot use the browser %s: %w", given, err)
		}
		return program, nil
	}
	for _, name := range names {
		if program, err := exec.LookPath(name); err == nil {
			return program, nil
		}
	}
	for _, place := range places() {
		if info, err := os.Stat(place); err == nil && !info.IsDir() {
			return place, nil
		}
	}
	return "", ErrNotFound
}

// Args are the browser's options for url: headless, with a profile of its
// own in profile, and no network but the loopback address. Every other
// address goes to a proxy that is not there; Chrome reaches loopback
// addresses without a proxy.
func Args(profile, url string) []string {
	return []string{
		"--headless=new",
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-default-apps",
		"--disable-sync",
		"--disable-features=Translate,OptimizationHints,MediaRouter,AutofillServerCommunication",
		"--metrics-recording-only",
		"--no-pings",
		"--mute-audio",
		"--password-store=basic",
		"--use-mock-keychain",
		"--proxy-server=http://127.0.0.1:9",
		"--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
		url,
	}
}

// Run opens url in program, headless, until ctx ends or the browser stops.
// The profile is made for this run and removed after. It returns what the
// browser printed last when it stops on its own with an error.
func Run(ctx context.Context, program, url string) error {
	profile, err := os.MkdirTemp("", "mdtap-browser-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(profile)
	var output tail
	cmd := exec.CommandContext(ctx, program, Args(profile, url)...)
	cmd.Stdout, cmd.Stderr = &output, &output
	cmd.WaitDelay = 5 * time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil // stopped by mdtap, once the page had reported or time was up
	}
	if err != nil {
		return fmt.Errorf("%s stopped: %v%s", filepath.Base(program), err, output.String())
	}
	return nil
}

// tail keeps the last lines a browser prints, for an error message.
type tail struct{ buf bytes.Buffer }

const tailBytes = 2048

func (t *tail) Write(p []byte) (int, error) {
	t.buf.Write(p)
	if extra := t.buf.Len() - tailBytes; extra > 0 {
		t.buf.Next(extra)
	}
	return len(p), nil
}

func (t *tail) String() string {
	text := strings.TrimSpace(t.buf.String())
	if text == "" {
		return ""
	}
	return ": " + text
}

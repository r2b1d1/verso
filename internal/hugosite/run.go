package hugosite

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/r2b1d1/verso/internal/hugo"
)

// run builds the project in dir into out with Hugo, passing its warnings and
// errors on.
func (b *builder) run(ctx context.Context, dir, out string) error {
	args := []string{
		"--source", dir,
		"--destination", out,
		"--cacheDir", filepath.Join(dir, ".cache"),
		"--noBuildLock",
		"--logLevel", "warn",
	}
	timeout := b.opts.Timeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	var log bytes.Buffer
	var path []string
	if b.opts.Sass != "" {
		path = append(path, b.opts.Sass)
	}
	err := hugo.Run(ctx, b.opts.Hugo, dir, args, timeout, io.Discard, &log, path...)
	warnings := b.report(log.String(), dir)
	var exit interface{ ExitCode() int }
	switch {
	case errors.As(err, &exit):
		return fmt.Errorf("Hugo could not build the site (it exited with code %d; its messages are above, and --strict or a theme change may not help: check the page named there)", exit.ExitCode())
	case err != nil:
		return err
	case b.opts.Strict && warnings > 0:
		return ErrWarnings
	}
	return nil
}

// report passes Hugo's messages on, worded as verso's own, and counts the
// warnings. Strict mode fails after the build rather than at Hugo's first
// warning, so that all of them are listed.
func (b *builder) report(log, dir string) int {
	// The messages name files of the temporary project; leave its path out.
	log = strings.ReplaceAll(log, dir+string(filepath.Separator), "")
	warnings := 0
	for line := range strings.Lines(log) {
		if rest, ok := strings.CutPrefix(line, "WARN"); ok {
			warnings++
			line = "verso: warning: " + strings.TrimLeft(rest, " ")
		}
		fmt.Fprint(b.opts.Warn, line)
	}
	return warnings
}

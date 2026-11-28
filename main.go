// Command mdtap edits the markdown files of a folder in the browser.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"mdtap/internal/picker"
	"mdtap/internal/server"
	"mdtap/internal/workspace"
	"mdtap/web"
)

var version = "dev" // set by the Makefile

type options struct {
	dir          string
	dirGiven     bool
	pick         bool
	port         uint
	noOpen       bool
	remoteImages bool
	version      bool
}

const usage = `Usage: mdtap [flags] [directory]

Edit the markdown files of a directory (default: the current one) in the browser.
On Windows, starting mdtap without a directory by double click asks for a folder.

Flags:
`

func parse(args []string, output io.Writer) (options, error) {
	o := options{dir: "."}
	fs := flag.NewFlagSet("mdtap", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.BoolVar(&o.pick, "pick", false, "choose the directory in a dialog")
	fs.UintVar(&o.port, "port", 0, "port on 127.0.0.1 (default: a free one)")
	fs.BoolVar(&o.noOpen, "no-open", false, "do not open the browser")
	fs.BoolVar(&o.remoteImages, "remote-images", false, "load images from the internet")
	fs.BoolVar(&o.version, "version", false, "print the version")
	fs.Usage = func() {
		fmt.Fprint(output, usage)
		fs.PrintDefaults()
	}

	// The flag package stops at the first argument, so resume after it.
	var dirs []string
	for {
		if err := fs.Parse(args); err != nil {
			return o, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		// "--" ends the flags: everything after it is a directory.
		if used := len(args) - len(rest); used > 0 && args[used-1] == "--" {
			dirs = append(dirs, rest...)
			break
		}
		dirs = append(dirs, rest[0])
		args = rest[1:]
	}

	var err error
	switch {
	case len(dirs) > 1:
		err = fmt.Errorf("expected one directory, got %d", len(dirs))
	case o.port > 65535:
		err = fmt.Errorf("invalid port %d", o.port)
	case len(dirs) == 1 && dirs[0] == "":
		err = errors.New("the directory is empty")
	case len(dirs) == 1:
		o.dir, o.dirGiven = dirs[0], true
	}
	if err != nil {
		fmt.Fprintln(output, "mdtap:", err)
	}
	return o, err
}

// run serves until ctx is cancelled.
func run(ctx context.Context, o options, stdout, stderr io.Writer) error {
	ws, err := workspace.Open(o.dir)
	if err != nil {
		return err
	}
	defer ws.Close()

	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(o.port))))
	if err != nil {
		return err
	}
	defer listener.Close()

	site, err := server.New(server.Config{
		Workspace:    ws,
		UI:           web.UI(),
		Host:         listener.Addr().String(),
		RemoteImages: o.remoteImages,
	})
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           site.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
	}

	url := site.LaunchURL()
	fmt.Fprintf(stdout, "Serving %s (Ctrl+C to stop)\n%s\n", ws.Dir(), url)

	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	if !o.noOpen {
		if err := openBrowser(url); err != nil {
			fmt.Fprintf(stderr, "mdtap: could not open a browser, use the address above: %v\n", err)
		}
	}

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	// Let a save in progress finish.
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

// needsPicker decides whether to ask for the directory in a dialog. A double
// click gives no useful current directory, so it asks too.
func needsPicker(o options, ownsConsole bool) bool {
	return o.pick || (ownsConsole && !o.dirGiven)
}

// usageError marks bad arguments, which parse has already explained.
type usageError struct{ error }

// start parses the arguments, asks for a folder if needed and serves it.
func start(args []string, ownsConsole bool) error {
	o, err := parse(args, os.Stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return nil
	case err != nil:
		return usageError{err}
	case o.version:
		fmt.Println("mdtap", version)
		return nil
	}
	if needsPicker(o, ownsConsole) {
		dir, chosen, err := picker.Folder(o.dir)
		if err != nil || !chosen {
			return err
		}
		o.dir = dir
	}
	if ownsConsole {
		fmt.Println("Close this window to stop mdtap.")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx, o, os.Stdout, os.Stderr)
}

func main() {
	ownsConsole := picker.OwnsConsole()
	err := start(os.Args[1:], ownsConsole)
	if err == nil {
		return
	}
	code := 2
	if !errors.As(err, new(usageError)) {
		fmt.Fprintln(os.Stderr, "mdtap:", err)
		code = 1
	}
	// The console closes with the program, so the message needs a dialog.
	if ownsConsole {
		picker.Error(err.Error())
	}
	os.Exit(code)
}

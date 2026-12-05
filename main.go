// Command mdtap edits the markdown files of a folder in the browser.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/r2b1d1/mdtap/internal/certificate"
	"github.com/r2b1d1/mdtap/internal/history"
	"github.com/r2b1d1/mdtap/internal/picker"
	"github.com/r2b1d1/mdtap/internal/server"
	"github.com/r2b1d1/mdtap/internal/workspace"
	"github.com/r2b1d1/mdtap/web"
)

// version is set by the Makefile.
var version = ""

// buildVersion is the version set at build time, or else the one Go recorded,
// as it does for "go install".
func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

// defaultPort spells MDTAP on a phone keypad, and no common service uses it.
const defaultPort = 63827

// dataFolder, in the user's home directory, holds what mdtap keeps between runs.
// Being hidden, it is never listed or served.
const dataFolder = ".mdtap"

type options struct {
	dir          string
	dirGiven     bool
	pick         bool
	port         uint
	open         bool
	openGiven    bool
	plainHTTP    bool
	publicURL    string // the address behind a reverse proxy, or empty
	dataDir      string // mdtap's own folder, for its key; not a flag
	remoteImages bool
	version      bool
}

const usage = `Usage: mdtap [flags] [directory]

Edit the markdown files of a directory (default: the current one) in the browser.
Open the printed address, or use --open. mdtap serves HTTPS with a certificate it
signs itself, so the browser warns on the first visit. On Windows, starting mdtap by double
click opens the browser, and asks for a folder when none is given.

Flags:
`

func parse(args []string, output io.Writer) (options, error) {
	o := options{dir: "."}
	fs := flag.NewFlagSet("mdtap", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.BoolVar(&o.pick, "pick", false, "choose the directory in a dialog")
	fs.UintVar(&o.port, "port", defaultPort, "port on 127.0.0.1, or 0 for any free one")
	fs.BoolVar(&o.open, "open", false, "open the browser (default only for a Windows double click)")
	fs.BoolVar(&o.plainHTTP, "http", false, "serve plain HTTP, for use behind a reverse proxy")
	fs.StringVar(&o.publicURL, "public-url", "", "the `address` a reverse proxy serves mdtap at, such as https://notes.example.com")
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

	fs.Visit(func(f *flag.Flag) { o.openGiven = o.openGiven || f.Name == "open" })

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
	if err == nil && o.publicURL != "" {
		o.publicURL, err = server.ParseOrigin(o.publicURL)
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
		return fmt.Errorf("cannot use port %d (is mdtap already running? choose another with --port): %w", o.port, err)
	}
	defer listener.Close()

	scheme := "https"
	if o.plainHTTP {
		scheme = "http"
	}
	origin := scheme + "://" + listener.Addr().String()
	if o.publicURL != "" {
		origin = o.publicURL
		if strings.HasPrefix(origin, "http://") {
			fmt.Fprintln(stderr, "mdtap: warning: with an http:// public address, the sign-in code and your files travel unencrypted")
		}
	}
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		return err
	}
	site, err := server.New(server.Config{
		Workspace:    ws,
		History:      history.New(ws.Dir()),
		UI:           web.UI(),
		Origin:       origin,
		Port:         port,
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
		ErrorLog:          log.New(quietHandshakes{stderr}, "mdtap: ", 0),
	}

	url := site.LaunchURL()
	fmt.Fprintf(stdout, "Serving %s (Ctrl+C to stop)\n", ws.Dir())
	serve := func() error { return srv.Serve(listener) }
	if !o.plainHTTP {
		cert, err := certificate.LoadOrCreate(o.dataDir)
		if err != nil {
			return fmt.Errorf("cannot keep a certificate in %q (use --http to serve without one): %w", o.dataDir, err)
		}
		srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		serve = func() error { return srv.ServeTLS(listener, "", "") }
		fmt.Fprintf(stdout, "Self-signed certificate, SHA-256 %s\n", certificate.Fingerprint(cert))
	}
	fmt.Fprintln(stdout, url)

	done := make(chan error, 1)
	go func() { done <- serve() }()
	if o.open {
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

// quietHandshakes drops the server's note about every browser that has not yet
// accepted the self-signed certificate, and passes on everything else.
type quietHandshakes struct{ to io.Writer }

func (q quietHandshakes) Write(line []byte) (int, error) {
	if strings.Contains(string(line), "TLS handshake error") {
		return len(line), nil
	}
	return q.to.Write(line)
}

// prepareDataDir creates mdtap's folder if it is missing, private to the user,
// and returns its path. An existing one is made private to the user too, as it may be open to others.
func prepareDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, dataFolder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// An existing folder may be open to others. Windows ignores this.
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// needsPicker decides whether to ask for the directory in a dialog. A double
// click gives no useful current directory, so it asks too.
func needsPicker(o options, ownsConsole bool) bool {
	return o.pick || (ownsConsole && !o.dirGiven)
}

// shouldOpen decides whether to open the browser. A double click has no terminal
// to copy the address from; --open and --open=false override either way.
func shouldOpen(o options, ownsConsole bool) bool {
	if o.openGiven {
		return o.open
	}
	return ownsConsole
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
		fmt.Println("mdtap", buildVersion())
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
	o.open = shouldOpen(o, ownsConsole)
	if o.dataDir, err = prepareDataDir(); err != nil {
		if !o.plainHTTP {
			return fmt.Errorf("cannot create the %s folder in your home directory (use --http to serve without it): %w", dataFolder, err)
		}
		fmt.Fprintln(os.Stderr, "mdtap: warning:", err)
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

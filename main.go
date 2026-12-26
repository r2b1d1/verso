// Command verso edits the markdown files of a folder in the browser.
package main

import (
	"bufio"
	"cmp"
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
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/r2b1d1/verso/internal/certificate"
	"github.com/r2b1d1/verso/internal/comments"
	"github.com/r2b1d1/verso/internal/folders"
	"github.com/r2b1d1/verso/internal/history"
	"github.com/r2b1d1/verso/internal/hugo"
	"github.com/r2b1d1/verso/internal/hugosite"
	"github.com/r2b1d1/verso/internal/picker"
	"github.com/r2b1d1/verso/internal/seen"
	"github.com/r2b1d1/verso/internal/server"
	"github.com/r2b1d1/verso/internal/watch"
	"github.com/r2b1d1/verso/internal/workspace"
	"github.com/r2b1d1/verso/web"
	"golang.org/x/term"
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

// defaultPort is not registered to any common service. It spelled the old name,
// mdtap, on a phone keypad; it stays so that bookmarks and restarts keep working.
const defaultPort = 63827

// maxPortTries is how many ports in a row verso tries, from the default one, when that one is taken.
const maxPortTries = 100

// dataFolder, in the user's home directory, holds what verso keeps between runs.
// Being hidden, it is never listed or served.
const dataFolder = ".verso"

type options struct {
	dir          string
	dirGiven     bool
	more         []string // further directories, served with dir as one tree
	pick         bool
	port         uint
	portGiven    bool // --port was passed, so that port is used as given
	open         bool
	openGiven    bool
	show         string // the file to show first, as file or file#heading
	plainHTTP    bool
	publicURL    string // the address behind a reverse proxy, or empty
	dataDir      string // verso's own folder, for its key; not a flag
	remoteImages bool
	version      bool
	comments     bool   // print the comments on the folder's files, and exit
	installHugo  bool   // download Hugo, after asking, and exit
	removeHugo   bool   // delete the downloaded Hugo and Dart Sass, after asking, and exit
	removeTheme  string // delete a downloaded theme, or all of them, after asking, and exit
	yes          bool   // agree to removals without asking, for scripts
	allowDL      bool   // agree to downloads without asking, for scripts
	completion   string // print the completion script of this shell and exit
	quiet        bool   // leave out the lines that say what verso is doing; warnings, errors and questions stay
	build        bool   // write a static site with Hugo instead of serving
	out          string // where --build writes
	baseURL      string // where the built site is served, or empty
	strict       bool   // --build fails on warnings
	theme        string // the Hugo theme, or empty for the site map's
	browser      string // draws the diagrams for --build: a program, "none", or empty to find one
}

const usage = `Usage: verso [--quiet] [flags] [directory ...]
       verso --build [--theme name] [--out folder] [--base-url URL] [--strict] [--browser program] [--allow-download] [--quiet] [directory]
       verso --comments [directory ...]
       verso --install-hugo [--allow-download]
       verso [--remove-hugo] [--remove-theme name|all] [--yes]
       verso --completion bash|zsh|fish|powershell

Edit the markdown files of a directory (default: the current one) in the browser.
Several directories are listed in one page, one entry each.
Open the printed address, or use --open. verso serves HTTPS with a certificate it
signs itself, so the browser warns on the first visit. On Windows, starting verso by double
click opens the browser, and asks for a folder when none is given.

With --build, verso writes a static website of the directory with Hugo instead,
for GitHub Pages or any web server, from the site map in site/site.yml. It
asks before downloading Hugo the first time. Diagrams that have no picture in
site/diagrams yet are drawn with an installed Chrome, Chromium or Edge, headless.

Flags:
`

// newFlagSet defines the flags, which parse reads and the completion scripts list.
func newFlagSet(o *options, output io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("verso", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.BoolVar(&o.pick, "pick", false, "choose the directory in a dialog")
	fs.UintVar(&o.port, "port", defaultPort, "port on 127.0.0.1, or 0 for any free one")
	fs.BoolVar(&o.open, "open", false, "open the browser (default only for a Windows double click)")
	fs.StringVar(&o.show, "show", "", "show a `file` of the directory first, as file or file#heading")
	fs.BoolVar(&o.plainHTTP, "http", false, "serve plain HTTP, for use behind a reverse proxy")
	fs.StringVar(&o.publicURL, "public-url", "", "the `address` a reverse proxy serves verso at, such as https://notes.example.com")
	fs.BoolVar(&o.remoteImages, "remote-images", false, "load images from the internet")
	fs.BoolVar(&o.version, "version", false, "print the version")
	fs.BoolVar(&o.comments, "comments", false, "print the comments written on the files of the directory, and exit")
	fs.BoolVar(&o.installHugo, "install-hugo", false, "download Hugo "+hugo.Version+" for building sites, after asking, and exit")
	fs.BoolVar(&o.removeHugo, "remove-hugo", false, "delete the Hugo and Dart Sass that verso downloaded, after asking, and exit")
	fs.StringVar(&o.removeTheme, "remove-theme", "", "delete a downloaded Hugo `theme`, one of "+strings.Join(hugosite.ThemeNames(), ", ")+", or all, after asking, and exit")
	fs.StringVar(&o.completion, "completion", "", "print the tab-completion script for a `shell`, one of "+strings.Join(shells, ", ")+", and exit")
	fs.BoolVar(&o.quiet, "quiet", false, "say less: leave out the lines that tell what verso is doing; warnings, errors and questions stay")
	fs.BoolVar(&o.yes, "yes", false, "with --remove-hugo or --remove-theme: remove without asking, for scripts")
	fs.BoolVar(&o.allowDL, "allow-download", false, "with --build or --install-hugo: download Hugo without asking, for scripts")
	fs.BoolVar(&o.build, "build", false, "write a static website of the directory with Hugo and exit")
	fs.StringVar(&o.out, "out", "", "with --build: the `folder` to write the site to (default: the site map's, in the directory)")
	fs.StringVar(&o.baseURL, "base-url", "", "with --build: the `address` the site is served at, such as https://example.github.io/docs/")
	fs.BoolVar(&o.strict, "strict", false, "with --build: fail when there are warnings")
	fs.StringVar(&o.browser, "browser", "", "with --build: the `program` that draws diagrams, a Chrome, Chromium or Edge, or none (default: the first one installed)")
	fs.StringVar(&o.theme, "theme", "", "with --build: the Hugo `theme`, one of "+strings.Join(hugosite.ThemeNames(), ", ")+" (default: the site map's, else "+hugosite.DefaultTheme+")")
	fs.Usage = func() {
		fmt.Fprint(output, usage)
		fs.PrintDefaults()
	}
	return fs
}

func parse(args []string, output io.Writer) (options, error) {
	o := options{dir: "."}
	fs := newFlagSet(&o, output)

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

	var given []string
	fs.Visit(func(f *flag.Flag) {
		o.openGiven = o.openGiven || f.Name == "open"
		o.portGiven = o.portGiven || f.Name == "port"
		given = append(given, f.Name)
	})

	var err error
	switch {
	case len(dirs) > folders.Max:
		err = fmt.Errorf("expected at most %d directories, got %d", folders.Max, len(dirs))
	case o.port > 65535:
		err = fmt.Errorf("invalid port %d", o.port)
	case slices.Contains(dirs, ""):
		err = errors.New("the directory is empty")
	case len(dirs) > 0:
		o.dir, o.dirGiven = dirs[0], true
		if len(dirs) > 1 {
			o.more = dirs[1:]
		}
	}
	if err == nil {
		err = checkMode(o, given, len(dirs))
	}
	if err == nil && o.theme != "" && !slices.Contains(hugosite.ThemeNames(), o.theme) {
		err = fmt.Errorf("unknown theme %q: choose one of %s", o.theme, strings.Join(hugosite.ThemeNames(), ", "))
	}
	if err == nil && slices.Contains(given, "completion") && !slices.Contains(shells, o.completion) {
		err = fmt.Errorf("unknown shell %q: choose one of %s", o.completion, strings.Join(shells, ", "))
	}
	if err == nil && slices.Contains(given, "remove-theme") {
		switch {
		case o.removeTheme == "":
			err = errors.New("--remove-theme needs a theme name, or all")
		case o.removeTheme != hugo.AllThemes && !slices.Contains(hugosite.ThemeNames(), o.removeTheme):
			err = fmt.Errorf("unknown theme %q: choose one of %s, or all", o.removeTheme, strings.Join(hugosite.ThemeNames(), ", "))
		}
	}
	if err == nil && o.baseURL != "" {
		o.baseURL, err = hugosite.ParseBaseURL(o.baseURL)
	}
	if err == nil && o.publicURL != "" {
		o.publicURL, err = server.ParseOrigin(o.publicURL)
	}
	if err != nil {
		fmt.Fprintln(output, "verso:", err)
	}
	return o, err
}

// serverFlags and buildFlags belong to one mode each.
var (
	serverFlags = []string{"pick", "port", "open", "show", "http", "public-url", "remote-images"}
	buildFlags  = []string{"out", "base-url", "strict", "theme", "browser"}
)

// checkMode refuses flags that would silently do nothing.
func checkMode(o options, given []string, dirs int) error {
	removing := o.removeHugo || slices.Contains(given, "remove-theme")
	switch {
	case slices.Contains(given, "completion"):
		if len(given) > 1 || dirs > 0 {
			return errors.New("--completion cannot be used with anything else")
		}
		return nil
	case o.installHugo && removing:
		return errors.New("--install-hugo cannot be used with --remove-hugo or --remove-theme")
	case o.installHugo:
		for _, name := range given {
			if name != "install-hugo" && name != "allow-download" {
				return fmt.Errorf("--%s cannot be used with --install-hugo", name)
			}
		}
		if dirs > 0 {
			return errors.New("--install-hugo takes no directory")
		}
		return nil
	case removing:
		for _, name := range given {
			if !slices.Contains([]string{"remove-hugo", "remove-theme", "yes"}, name) {
				return fmt.Errorf("--%s cannot be used with --remove-hugo or --remove-theme", name)
			}
		}
		if dirs > 0 {
			return errors.New("--remove-hugo and --remove-theme take no directory")
		}
		return nil
	}
	switch {
	case dirs > 1 && o.build:
		return errors.New("--build takes one directory")
	case dirs > 1 && o.pick:
		return errors.New("--pick cannot be used with several directories")
	}
	if o.comments {
		for _, name := range given {
			if name != "comments" && name != "quiet" {
				return fmt.Errorf("--%s cannot be used with --comments", name)
			}
		}
		return nil
	}
	for _, name := range given {
		switch {
		case o.build && slices.Contains(serverFlags, name):
			return fmt.Errorf("--%s cannot be used with --build", name)
		case !o.build && slices.Contains(buildFlags, name):
			return fmt.Errorf("--%s needs --build", name)
		case !o.build && name == "allow-download":
			return errors.New("--allow-download needs --build or --install-hugo")
		case name == "yes":
			return errors.New("--yes needs --remove-hugo or --remove-theme")
		}
	}
	return nil
}

// errDeclined ends an install that the user did not agree to.
var errDeclined = errors.New("Hugo was not downloaded")

// askDownload says what would be downloaded and asks the user to agree,
// unless allow says so already. Without a terminal it refuses.
func askDownload(what string, plan []hugo.Download, allow, interactive bool, stdin io.Reader, stdout io.Writer) error {
	fmt.Fprintf(stdout, "verso needs %s to build sites with Hugo. It would download\n", what)
	for _, d := range plan {
		fmt.Fprintf(stdout, "  %s (%s)\n  from %s\n  into %s\n", d.File, fileSize(d.Size), d.URL, d.Folder)
	}
	if len(plan) == 1 {
		fmt.Fprintln(stdout, "The file is checked against the checksum built into verso before it is used.")
	} else {
		fmt.Fprintln(stdout, "Each file is checked against the checksum built into verso before it is used.")
	}
	switch {
	case allow:
	case !interactive:
		return errors.New("not downloading without asking: run in a terminal, or add --allow-download")
	default:
		fmt.Fprint(stdout, "Download it? [y/N] ")
		if !agreed(stdin) {
			return errDeclined
		}
	}
	fmt.Fprintln(stdout, "Downloading…")
	return nil
}

// fileSize says how large a download is, in kB below a megabyte.
func fileSize(bytes int64) string {
	if bytes < 1e6 {
		return fmt.Sprintf("%d kB", (bytes+999)/1000)
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/1e6)
}

// installHugo downloads Hugo once the user agrees, or finds the one already
// downloaded, and shows that it runs.
func installHugo(ctx context.Context, in *hugo.Installer, allow, interactive bool, stdin io.Reader, stdout io.Writer) (string, error) {
	program, err := in.Find()
	if errors.Is(err, hugo.ErrNotInstalled) {
		plan, perr := in.Plan()
		if perr != nil {
			return "", perr
		}
		if err := askDownload("Hugo "+hugo.Version, []hugo.Download{plan}, allow, interactive, stdin, stdout); err != nil {
			return "", err
		}
		program, err = in.Install(ctx)
	}
	if err != nil {
		return "", err
	}
	line, err := hugo.Check(ctx, program)
	if err != nil {
		return "", err
	}
	fmt.Fprintf(stdout, "Hugo is ready: %s\n  %s\n", program, line)
	return program, nil
}

// installTheme downloads a Hugo theme once the user agrees, unless it is
// downloaded already.
func installTheme(ctx context.Context, in *hugo.Installer, name string, allow, interactive bool, stdin io.Reader, stdout, info io.Writer) error {
	dir, _, err := in.FindTheme(name)
	if !errors.Is(err, hugo.ErrNotInstalled) {
		if err == nil {
			fmt.Fprintf(info, "Theme files: %s\n", dir)
		}
		return err
	}
	plan, err := in.PlanTheme(name)
	if err != nil {
		return err
	}
	if err := askDownload("the Hugo theme "+name, plan, allow, interactive, stdin, stdout); err != nil {
		return err
	}
	dir, err = in.InstallTheme(ctx, name)
	if err == nil {
		fmt.Fprintf(info, "Theme downloaded and checked: %s\n", dir)
	}
	return err
}

// installSass downloads Dart Sass, which theme needs, once the user agrees,
// unless it is downloaded already, and returns its folder.
func installSass(ctx context.Context, in *hugo.Installer, theme string, allow, interactive bool, stdin io.Reader, stdout, info io.Writer) (string, error) {
	dir, err := in.FindSass()
	if !errors.Is(err, hugo.ErrNotInstalled) {
		if err == nil {
			fmt.Fprintf(info, "Dart Sass: %s\n", dir)
		}
		return dir, err
	}
	plan, err := in.PlanSass()
	if err != nil {
		return "", err
	}
	if err := askDownload("Dart Sass "+hugo.SassVersion+" for the theme "+theme, []hugo.Download{plan}, allow, interactive, stdin, stdout); err != nil {
		return "", err
	}
	dir, err = in.InstallSass(ctx)
	if err == nil {
		fmt.Fprintf(info, "Dart Sass downloaded and checked: %s\n", dir)
	}
	return dir, err
}

// agreed reads one answer; only "y" or "yes" agrees.
func agreed(stdin io.Reader) bool {
	line, _ := bufio.NewReader(io.LimitReader(stdin, 256)).ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes"
}

// isTerminal reports whether f is a terminal a person can answer in; a
// device such as /dev/null is not.
func isTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

// build writes the static site with Hugo, downloading Hugo first if the user agrees.
func build(ctx context.Context, o options, in *hugo.Installer, interactive bool, stdin io.Reader, stdout, stderr io.Writer) error {
	info := o.info(stdout)
	ws, err := workspace.Open(o.dir)
	if err != nil {
		return fmt.Errorf("cannot open the folder %s: %w", o.dir, err)
	}
	defer ws.Close()
	fmt.Fprintf(info, "Reading the site map %s of %s\n", hugosite.SiteMapPath, ws.Dir())
	m, err := hugosite.ReadSiteMap(ws)
	if err != nil {
		return err
	}
	theme := cmp.Or(o.theme, m.Theme, hugosite.DefaultTheme)
	fmt.Fprintf(info, "Theme: %s\n", theme)
	program, err := in.Find()
	if errors.Is(err, hugo.ErrNotInstalled) {
		fmt.Fprintln(info, "Hugo is not downloaded yet.")
		program, err = installHugo(ctx, in, o.allowDL, interactive, stdin, stdout)
	} else if err == nil {
		fmt.Fprintf(info, "Hugo: %s\n", program)
	}
	if err != nil {
		return fmt.Errorf("Hugo is not ready: %w", err)
	}
	if err := installTheme(ctx, in, theme, o.allowDL, interactive, stdin, stdout, info); err != nil {
		return fmt.Errorf("the theme %s is not ready: %w", theme, err)
	}
	var sass string
	if hugosite.NeedsSass(theme) {
		if sass, err = installSass(ctx, in, theme, o.allowDL, interactive, stdin, stdout, info); err != nil {
			return fmt.Errorf("Dart Sass, which the theme %s needs, is not ready: %w", theme, err)
		}
	}
	if err := drawDiagrams(ctx, ws, m, o.browser, info, stderr); err != nil {
		return err
	}
	fmt.Fprintln(info, "Building the site with Hugo…")
	err = hugosite.Build(ctx, ws, m, hugosite.Options{
		Hugo: program, Theme: theme, Themes: in, Sass: sass, Out: o.out, BaseURL: o.baseURL, Strict: o.strict, Warn: stderr,
	})
	if err != nil {
		return err
	}
	out, _ := filepath.Abs(hugosite.OutFolder(ws, m, o.out))
	fmt.Fprintf(info, "Built the site of %s in %s\n", ws.Dir(), out)
	return nil
}

// info is where the lines that say what verso is doing go: w, or nowhere
// with --quiet.
func (o options) info(w io.Writer) io.Writer {
	if o.quiet {
		return io.Discard
	}
	return w
}

// listen opens the port on 127.0.0.1. A port that was asked for (--port), 0 (any free one) and a
// public address behind a reverse proxy are used as given, or reported when they are taken: a
// script, a bookmark or a proxy depends on that port. The default port gives way instead, so that
// a second verso starts on the next free port.
func listen(o options, info io.Writer) (net.Listener, error) {
	address := func(port uint) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))) }
	if o.portGiven || o.port == 0 || o.publicURL != "" {
		listener, err := net.Listen("tcp4", address(o.port))
		if err != nil {
			return nil, fmt.Errorf("cannot use port %d (is verso already running? choose another with --port): %w", o.port, err)
		}
		return listener, nil
	}
	last := min(o.port+maxPortTries-1, 65535)
	for port := o.port; port <= last; port++ {
		listener, err := net.Listen("tcp4", address(port))
		if err == nil {
			if port != o.port {
				fmt.Fprintf(info, "Port %d is in use; using %d\n", o.port, port)
			}
			return listener, nil
		}
		if !portTaken(err) {
			return nil, fmt.Errorf("cannot use port %d: %w", port, err)
		}
	}
	return nil, fmt.Errorf("ports %d to %d are all in use (is verso already running? choose one with --port)", o.port, last)
}

// portTaken reports whether err says that another program holds the port.
func portTaken(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	if errno == syscall.EADDRINUSE {
		return true
	}
	// Windows says WSAEADDRINUSE, or WSAEACCES for a port that it keeps in reserve.
	return runtime.GOOS == "windows" && (errno == 10048 || errno == 10013)
}

// openFolders opens the directories, which must be apart from one another, so
// that each file is listed once.
func openFolders(dirs []string) ([]*workspace.Workspace, error) {
	var spaces []*workspace.Workspace
	for _, dir := range dirs {
		ws, err := workspace.Open(dir)
		if err != nil {
			return nil, fmt.Errorf("cannot open the folder %s: %w", dir, err)
		}
		for _, other := range spaces {
			if within(ws.Dir(), other.Dir()) || within(other.Dir(), ws.Dir()) {
				return nil, fmt.Errorf("the folders %s and %s overlap: give each folder once, and none inside another", other.Dir(), ws.Dir())
			}
		}
		spaces = append(spaces, ws)
	}
	return spaces, nil
}

// within reports whether dir is parent, or inside it.
func within(dir, parent string) bool {
	rel, err := filepath.Rel(parent, dir)
	return err == nil && filepath.IsLocal(rel)
}

// run serves until ctx is cancelled.
func run(ctx context.Context, o options, stdout, stderr io.Writer) error {
	info := o.info(stdout)
	spaces, err := openFolders(append([]string{o.dir}, o.more...))
	if err != nil {
		return err
	}
	var dirs, names []string
	for _, ws := range spaces {
		defer ws.Close()
		dirs = append(dirs, ws.Dir())
	}
	ws := spaces[0]
	fmt.Fprintf(info, "verso %s\n", buildVersion())
	if len(spaces) == 1 {
		fmt.Fprintf(info, "Folder: %s\n", ws.Dir())
	} else {
		names = folders.Names(dirs)
		for i, dir := range dirs {
			fmt.Fprintf(info, "Folder %q: %s\n", names[i], dir)
		}
	}

	listener, err := listen(o, info)
	if err != nil {
		return err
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
			fmt.Fprintln(stderr, "verso: warning: with an http:// public address, the sign-in code and your files travel unencrypted")
		}
	}
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		return err
	}
	var events io.Writer
	if !o.quiet {
		events = stdout
	}
	var set folders.Set
	var watchers []*watch.Watcher
	for i, ws := range spaces {
		repo := history.New(ws.Dir())
		of := ""
		if len(spaces) > 1 {
			of = fmt.Sprintf(" of %q", names[i])
		}
		switch {
		case repo == nil:
			fmt.Fprintf(info, "File history%s: off (git was not found)\n", of)
		case !repo.Available():
			fmt.Fprintf(info, "File history%s: off (the folder is not in a git repository)\n", of)
		default:
			fmt.Fprintf(info, "File history%s: on (the folder is in a git repository)\n", of)
		}
		// Starts nothing until a browser listens, and stops when the last one leaves.
		changes := watch.New(watch.Config{Dir: ws.Dir(), Document: workspace.Listed, SkipDir: workspace.SkipsDir, Log: server.Logf(events)})
		defer changes.Close()
		watchers = append(watchers, changes)
		f := folders.Folder{Docs: ws, History: repo, Seen: seen.New(o.dataDir, ws.Dir()), Comments: comments.New(o.dataDir, ws.Dir()), Changes: changes}
		if len(spaces) > 1 {
			f.Name = names[i]
		}
		set = append(set, f)
	}
	config := server.Config{
		Log:          events,
		UI:           web.UI(),
		Origin:       origin,
		Port:         port,
		RemoteImages: o.remoteImages,
		DataDir:      o.dataDir,
	}
	if len(set) == 1 {
		one := set[0]
		config.Workspace, config.History, config.Seen, config.Comments, config.Changes = one.Docs, one.History, one.Seen, one.Comments, one.Changes
	} else {
		config.Folders, config.History, config.Changes = set, folders.History{Set: set}, folders.Changes{Set: set}
		config.Seen, config.Comments = folders.Seen{Folders: set}, folders.Comments{Folders: set}
	}
	show, heading, _ := strings.Cut(filepath.ToSlash(o.show), "#")
	if o.show != "" {
		verify := ws.Verify
		if len(set) > 1 {
			verify = set.Verify
		}
		if err := verify(show); err != nil {
			return fmt.Errorf("cannot show %s: it is not a file that verso lists (with several directories, start it with the entry's name): %w", show, err)
		}
	}
	switch {
	case len(set) > 1:
		fmt.Fprintln(info, "Static site: off with several directories")
	case o.dataDir == "":
		fmt.Fprintln(info, "Static site: off (no data folder; see the warning above)")
	default:
		fmt.Fprintf(info, "Static site: on, Hugo and themes are kept in %s\n", o.dataDir)
	}
	if o.remoteImages {
		fmt.Fprintln(info, "Remote images: allowed in pages")
	}
	site, err := server.New(config)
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
		ErrorLog:          log.New(quietHandshakes{stderr}, "verso: ", 0),
	}

	url := site.LaunchURLFor(show, heading)
	fmt.Fprintf(info, "Serving %s on %s (Ctrl+C to stop)\n", strings.Join(dirs, ", "), strings.Replace(origin, "://", " at ", 1))
	serve := func() error { return srv.Serve(listener) }
	if !o.plainHTTP {
		cert, err := certificate.LoadOrCreate(o.dataDir)
		if err != nil {
			return fmt.Errorf("cannot keep a certificate in %q (use --http to serve without one): %w", o.dataDir, err)
		}
		srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		serve = func() error { return srv.ServeTLS(listener, "", "") }
		fmt.Fprintf(info, "Self-signed certificate kept in %s, SHA-256 %s\n", o.dataDir, certificate.Fingerprint(cert))
		fmt.Fprintln(info, "Your browser warns about it on the first visit: that is expected.")
	}
	fmt.Fprintln(info, "Open this address to sign in; it works once:")
	fmt.Fprintln(stdout, url)

	done := make(chan error, 1)
	go func() { done <- serve() }()
	if o.open {
		fmt.Fprintln(info, "Opening your browser…")
		if err := openBrowser(url); err != nil {
			fmt.Fprintf(stderr, "verso: could not open a browser, use the address above: %v\n", err)
		}
	}

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		fmt.Fprintln(info, "Stopping: finishing any save in progress…")
	}
	for _, changes := range watchers {
		changes.Close() // ends the streams, which would keep Shutdown waiting
	}
	// Let a save in progress finish.
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	fmt.Fprintln(info, "Stopped.")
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

// prepareDataDir creates verso's folder if it is missing, private to the user,
// and returns its path. An existing one is made private to the user too, as it may be open to others.
func prepareDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, dataFolder)
	if err := moveOldDataDir(home, os.Stderr); err != nil {
		return "", err
	}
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
		fmt.Println("verso", buildVersion())
		return nil
	case o.comments:
		dataDir, err := existingDataDir()
		if err != nil {
			return err
		}
		for _, dir := range append([]string{o.dir}, o.more...) {
			// With several folders each path starts with its folder, as given.
			prefix := ""
			if len(o.more) > 0 {
				prefix = filepath.ToSlash(dir)
			}
			if err := printComments(dir, prefix, dataDir, os.Stdout, os.Stderr); err != nil {
				return err
			}
		}
		return nil
	case o.completion != "":
		script, err := completionScript(o.completion)
		if err != nil {
			return usageError{err}
		}
		fmt.Print(script)
		return nil
	case o.removeHugo || o.removeTheme != "":
		dataDir, err := existingDataDir()
		if err != nil {
			return err
		}
		return removeDownloads(o, hugo.New(dataDir), isTerminal(os.Stdin), os.Stdin, os.Stdout)
	case o.installHugo:
		dataDir, err := prepareDataDir()
		if err != nil {
			return fmt.Errorf("cannot create the %s folder in your home directory: %w", dataFolder, err)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		_, err = installHugo(ctx, hugo.New(dataDir), o.allowDL, isTerminal(os.Stdin), os.Stdin, os.Stdout)
		if errors.Is(err, errDeclined) {
			fmt.Println(err)
			return nil
		}
		return err
	case o.build:
		dataDir, err := prepareDataDir()
		if err != nil {
			return fmt.Errorf("cannot create the %s folder in your home directory: %w", dataFolder, err)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return build(ctx, o, hugo.New(dataDir), isTerminal(os.Stdin), os.Stdin, os.Stdout, os.Stderr)
	}
	if needsPicker(o, ownsConsole) {
		dir, chosen, err := picker.Folder(o.dir)
		if err != nil || !chosen {
			return err
		}
		o.dir = dir
	}
	if ownsConsole {
		fmt.Println("Close this window to stop verso.")
	}
	o.open = shouldOpen(o, ownsConsole)
	if o.dataDir, err = prepareDataDir(); err != nil {
		if !o.plainHTTP {
			return fmt.Errorf("cannot create the %s folder in your home directory (use --http to serve without it): %w", dataFolder, err)
		}
		fmt.Fprintln(os.Stderr, "verso: warning:", err)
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
		fmt.Fprintln(os.Stderr, "verso:", err)
		code = 1
	}
	// The console closes with the program, so the message needs a dialog.
	if ownsConsole {
		picker.Error(err.Error())
	}
	os.Exit(code)
}

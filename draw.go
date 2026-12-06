package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/r2b1d1/mdtap/internal/browser"
	"github.com/r2b1d1/mdtap/internal/hugosite"
	"github.com/r2b1d1/mdtap/internal/server"
	"github.com/r2b1d1/mdtap/internal/workspace"
	"github.com/r2b1d1/mdtap/web"
)

// drawTime bounds drawing the diagrams of a site in a headless browser.
const drawTime = 5 * time.Minute

// drawDiagrams draws the diagrams of the site that have no picture yet, as the
// app does: in a headless browser, on a page of a server that only lets it
// read those diagrams and save their pictures into site/diagrams. Without a
// browser, or when drawing fails, the build goes on: those diagrams show as
// code, with a warning.
func drawDiagrams(ctx context.Context, ws *workspace.Workspace, m *hugosite.SiteMap, given string, stdout, stderr io.Writer) error {
	if given == "none" {
		fmt.Fprintln(stdout, "Diagrams: not drawn (--browser none)")
		return nil
	}
	list, err := hugosite.Drawings(ws, m)
	if err != nil {
		return fmt.Errorf("reading the pages of the site map: %w", err)
	}
	missing := 0
	for _, d := range list {
		if !d.Drawn {
			missing++
		}
	}
	if missing == 0 {
		if len(list) > 0 {
			fmt.Fprintf(stdout, "Diagrams: %d, all drawn already\n", len(list))
		}
		return nil
	}
	program, err := browser.Find(given)
	if errors.Is(err, browser.ErrNotFound) {
		fmt.Fprintf(stderr, "mdtap: warning: %s, so %s; install Chrome, Chromium or Edge, or choose a program with --browser\n", err, undrawn(missing))
		return nil
	}
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "Drawing %d diagram(s) with %s (headless)…\n", missing, program)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		listener.Close()
		return err
	}
	reports := make(chan server.DrawReport, 1)
	site, err := server.New(server.Config{
		Workspace: ws,
		UI:        web.UI(),
		Origin:    "http://" + listener.Addr().String(),
		Port:      port,
		Drawn:     func(r server.DrawReport) { reports <- r },
	})
	if err != nil {
		listener.Close()
		return err
	}
	srv := &http.Server{Handler: site.Handler(), ReadHeaderTimeout: 5 * time.Second, MaxHeaderBytes: 32 << 10}
	go srv.Serve(listener)
	defer srv.Close()

	run, stop := context.WithTimeout(ctx, drawTime)
	defer stop()
	stopped := make(chan error, 1)
	go func() { stopped <- browser.Run(run, program, site.LaunchURLAt("/draw.html")) }()

	select {
	case r := <-reports:
		stop()
		<-stopped
		if r.Error != "" {
			fmt.Fprintf(stderr, "mdtap: warning: the diagrams could not be drawn, so %s: %s\n", undrawn(missing), strings.TrimSpace(r.Error))
		}
		if r.Error == "" && len(r.Failed) < missing {
			fmt.Fprintf(stdout, "Drew %d diagram(s)\n", missing-len(r.Failed))
		}
		for _, f := range r.Failed {
			fmt.Fprintf(stderr, "mdtap: warning: %s: a %s diagram could not be drawn, so it shows as code: %s\n", f.Path, f.Kind, strings.TrimSpace(f.Reason))
		}
	case err := <-stopped:
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case run.Err() != nil:
			fmt.Fprintf(stderr, "mdtap: warning: drawing the diagrams took more than %v, so %s\n", drawTime, undrawn(missing))
		case err != nil:
			fmt.Fprintf(stderr, "mdtap: warning: the browser could not draw the diagrams, so %s: %v\n", undrawn(missing), err)
		default:
			fmt.Fprintf(stderr, "mdtap: warning: the browser stopped before drawing the diagrams, so %s\n", undrawn(missing))
		}
	}
	return nil
}

func undrawn(n int) string {
	if n == 1 {
		return "1 diagram without a picture shows as code"
	}
	return fmt.Sprintf("%d diagrams without a picture show as code", n)
}

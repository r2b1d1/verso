package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/r2b1d1/verso/internal/pdf"
	"github.com/r2b1d1/verso/internal/workspace"
)

const (
	// maxPDFBody leaves room for the text and for the drawings sent with it.
	maxPDFBody  = maxBody + 24<<20
	maxDiagrams = 200
	// maxPictures bounds what the pictures of one document take together.
	maxPictures = 60 << 20
)

// exportTime bounds the wait for a PDF. It stays below the server's write
// timeout, so that the browser gets an answer.
const exportTime = 30 * time.Second

var langLine = regexp.MustCompile(`(?m)^lang:[ \t]*["']?([A-Za-z0-9-]+)`)

// documentLang is the language that the frontmatter of a document names, or "".
func documentLang(content string) string {
	rest, found := strings.CutPrefix(content, "---\n")
	if !found {
		return ""
	}
	front, _, closed := strings.Cut(rest, "\n---")
	if !closed {
		return ""
	}
	if m := langLine.FindStringSubmatch(front); m != nil {
		return m[1]
	}
	return ""
}

// exportPDF answers with the document of path as a PDF. The content is sent
// along, so that unsaved changes are exported too.
func (s *Server) exportPDF(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path     string  `json:"path"`
		Content  *string `json:"content"`
		Diagrams []struct {
			Kind   string  `json:"kind"`   // of a code block, or empty for a file
			Source string  `json:"source"` // the code of the block, or the file's path
			PNG    []byte  `json:"png"`
			Width  float64 `json:"width"`
		} `json:"diagrams"`
	}
	if !decode(w, r, maxPDFBody, &in) {
		return
	}
	if in.Content == nil || len(in.Diagrams) > maxDiagrams {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if len(*in.Content) > workspace.MaxFileSize {
		fail(w, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	// Only a document of the folder can be exported.
	file, err := s.docs.Read(in.Path)
	if err != nil {
		failWith(w, err)
		return
	}
	diagrams := map[string]pdf.Diagram{}
	for _, d := range in.Diagrams {
		key := pdf.FileKey(d.Source)
		if d.Kind != "" {
			key = pdf.DiagramKey(d.Kind, d.Source)
		}
		diagrams[key] = pdf.Diagram{PNG: d.PNG, Width: d.Width}
	}

	result, err := s.render(r.Context(), pdf.Options{Path: in.Path, Top: s.top, Content: *in.Content, Diagrams: diagrams, Image: s.pictures(), Lang: documentLang(file.Content)})
	switch {
	case r.Context().Err() != nil:
		return // the browser went away
	case errors.Is(err, errBusy):
		fail(w, http.StatusServiceUnavailable, "pdf_busy")
		return
	case errors.Is(err, context.DeadlineExceeded):
		fail(w, http.StatusServiceUnavailable, "pdf_timeout")
		return
	case errors.Is(err, pdf.ErrTooLong):
		fail(w, http.StatusRequestEntityTooLarge, "pdf_too_long")
		return
	case errors.Is(err, pdf.ErrTooComplex):
		fail(w, http.StatusUnprocessableEntity, "pdf_too_complex")
		return
	case err != nil:
		failWith(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "attachment")
	w.Header().Set("Content-Length", strconv.Itoa(len(result.PDF)))
	w.Header().Set("X-Verso-Missing", strconv.Itoa(len(result.Missing)))
	w.Write(result.PDF) // a failure means the client went away
}

var errBusy = errors.New("another export is running")

// render makes one PDF at a time, which bounds the memory used. Whoever asks
// gets an answer within exportTime, even when the work cannot be stopped at
// once; the next PDF starts only when it has.
func (s *Server) render(ctx context.Context, o pdf.Options) (pdf.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, s.exportTime)
	select {
	case s.exporting <- struct{}{}:
	case <-ctx.Done():
		cancel()
		return pdf.Result{}, errBusy
	}
	type outcome struct {
		result pdf.Result
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		defer cancel()
		defer func() { <-s.exporting }()
		result, err := pdf.Render(ctx, o)
		done <- outcome{result, err}
	}()
	select {
	case o := <-done:
		return o.result, o.err
	case <-ctx.Done():
		return pdf.Result{}, ctx.Err()
	}
}

// pictures reads the images of one document, up to a total size.
func (s *Server) pictures() func(string) ([]byte, error) {
	left := int64(maxPictures)
	return func(name string) ([]byte, error) {
		a, err := s.docs.Asset(name)
		if err != nil {
			return nil, err
		}
		defer a.Close()
		if a.Info.Size() > left {
			return nil, workspace.ErrTooLarge
		}
		data, err := io.ReadAll(io.LimitReader(a, min(left, workspace.MaxAssetSize)))
		left -= int64(len(data))
		return data, err
	}
}

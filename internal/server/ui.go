package server

import (
	"io"
	"io/fs"
	"net/http"
)

const notBuilt = `<!doctype html>
<meta charset="utf-8">
<title>verso</title>
<h1>UI not built</h1>
<p>This binary was built without the web interface. Run <code>make</code> and start it again.</p>
`

func (s *Server) uiHandler() http.Handler {
	files := http.FileServerFS(s.ui)
	if _, err := fs.Stat(s.ui, "index.html"); err != nil {
		files = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, notBuilt)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		files.ServeHTTP(w, r)
	})
}

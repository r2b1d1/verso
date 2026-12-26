package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r2b1d1/verso/internal/folders"
	"github.com/r2b1d1/verso/internal/workspace"
)

// The whole API with several folders: there is no single folder behind it.
func TestSeveralFolders(t *testing.T) {
	var set folders.Set
	f := setupWith(t, func(c *Config, _ string) {
		for _, name := range []string{"docs", "specs"} {
			dir := filepath.Join(t.TempDir(), name)
			os.MkdirAll(dir, 0o700)
			os.WriteFile(filepath.Join(dir, "a.md"), []byte("in "+name+"\n"), 0o600)
			ws, err := workspace.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { ws.Close() })
			set = append(set, folders.Folder{Name: name, Docs: ws})
		}
		c.Workspace, c.Folders = nil, set
	})
	f.signIn()

	if w := f.do("GET", "/api/tree", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"folders":true`) || !strings.Contains(w.Body.String(), `"specs/a.md"`) {
		t.Fatalf("tree: %d %s", w.Code, w.Body)
	}
	if w := f.do("GET", "/api/file?path=specs/a.md", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "in specs") {
		t.Fatalf("read: %d %s", w.Code, w.Body)
	}
	expect(t, "no folder", f.do("GET", "/api/file?path=a.md", ""), http.StatusNotFound, "not_found")
	expect(t, "across folders", f.do("GET", "/api/file?path=docs/../specs/a.md", ""), http.StatusForbidden, "forbidden")
	expect(t, "no static site", f.do("GET", "/api/site", ""), http.StatusNotFound, "not_found")
	expect(t, "no build", f.do("POST", "/api/site/build", "{}"), http.StatusNotFound, "not_found")
}

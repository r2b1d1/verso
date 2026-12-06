package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r2b1d1/mdtap/internal/hugosite"
)

func TestSiteMapAPI(t *testing.T) {
	f := setup(t, false)
	expect(t, "without sign-in", f.do("GET", "/api/site", ""), http.StatusUnauthorized, "unauthorized")
	f.signIn()

	os.WriteFile(filepath.Join(f.dir, "draft.md"), []byte("---\ndraft: true\n---\n# Draft\n"), 0o644)
	w := f.do("GET", "/api/site", "")
	if !strings.Contains(w.Body.String(), `"drafts":["draft.md"]`) {
		t.Errorf("drafts: %s", w.Body)
	}
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"siteMap":null`) || !strings.Contains(w.Body.String(), `"book"`) {
		t.Fatalf("no site map: %d %s", w.Code, w.Body)
	}
	expect(t, "diagrams without a site map", f.do("GET", "/api/site/diagrams", ""), http.StatusNotFound, "no_site_map")

	expect(t, "a page outside", f.do("PUT", "/api/site", `{"siteMap":{"pages":[{"page":"../x.md"}]}}`), http.StatusUnprocessableEntity, "bad_site_map")
	expect(t, "unknown field", f.do("PUT", "/api/site", `{"siteMap":{"pages":[{"page":"a.md"}],"x":1}}`), http.StatusBadRequest, "bad_request")
	expect(t, "without the write header", f.do("PUT", "/api/site", `{"siteMap":{"pages":[{"page":"a.md"}]}}`, func(r *http.Request) { r.Header.Del(writeHeader) }), http.StatusForbidden, "forbidden")

	os.WriteFile(filepath.Join(f.dir, "b.md"), []byte("```mermaid\ngraph TD; A-->B\n```\n"), 0o644)
	w = f.do("PUT", "/api/site", `{"siteMap":{"title":"Notes","pages":[{"page":"a.md"},{"section":"More","pages":[{"page":"b.md"}]}]}}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"title":"Notes"`) {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	saved, err := os.ReadFile(filepath.Join(f.dir, "site", "site.yml"))
	if err != nil || !strings.Contains(string(saved), "section: More") {
		t.Fatalf("site.yml: %s, %v", saved, err)
	}

	var list struct{ Diagrams []hugosite.Drawing }
	w = f.do("GET", "/api/site/diagrams", "")
	json.Unmarshal(w.Body.Bytes(), &list)
	if len(list.Diagrams) != 1 || list.Diagrams[0].Kind != "mermaid" || list.Diagrams[0].Drawn {
		t.Fatalf("diagrams: %s", w.Body)
	}
	key := list.Diagrams[0].Key
	body := func(key, svg string) string {
		data, _ := json.Marshal(map[string]string{"key": key, "svg": svg})
		return string(data)
	}
	expect(t, "a script", f.do("PUT", "/api/site/diagram", body(key, `<svg><script>x</script></svg>`)), http.StatusUnprocessableEntity, "bad_svg")
	expect(t, "another diagram", f.do("PUT", "/api/site/diagram", body(strings.Repeat("0", 64), `<svg/>`)), http.StatusNotFound, "not_found")
	expect(t, "a path for a key", f.do("PUT", "/api/site/diagram", body("../../a", `<svg/>`)), http.StatusNotFound, "not_found")
	if w := f.do("PUT", "/api/site/diagram", body(key, `<svg xmlns="http://www.w3.org/2000/svg"/>`)); w.Code != http.StatusNoContent {
		t.Fatalf("save drawing: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "site", "diagrams", key+".svg")); err != nil {
		t.Error(err)
	}
	// The pictures are files of the project, which the app can show.
	if w := f.do("GET", "/api/asset?path=site/diagrams/"+key+".svg", ""); w.Code != http.StatusOK {
		t.Errorf("picture: %d", w.Code)
	}
}

func TestBuildAsksBeforeDownloading(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	os.MkdirAll(filepath.Join(f.dir, "site"), 0o755)
	os.WriteFile(filepath.Join(f.dir, "site", "site.yml"), []byte("pages: [a.md]"), 0o644)
	expect(t, "without a data folder", f.do("POST", "/api/site/build", `{}`), http.StatusServiceUnavailable, "site_unavailable")

	data := t.TempDir()
	f = setupWith(t, func(c *Config, dir string) {
		c.DataDir = data
		os.MkdirAll(filepath.Join(dir, "site"), 0o755)
		os.WriteFile(filepath.Join(dir, "site", "site.yml"), []byte("pages: [a.md]"), 0o644)
	})
	f.signIn()
	w := f.do("POST", "/api/site/build", `{}`)
	var answer struct {
		Error     string
		Downloads []struct {
			What, URL string
			Size      int64
		}
	}
	json.Unmarshal(w.Body.Bytes(), &answer)
	if w.Code != http.StatusConflict || answer.Error != "download_needed" || len(answer.Downloads) != 2 ||
		!strings.HasPrefix(answer.Downloads[0].URL, "https://github.com/") || answer.Downloads[1].Size == 0 {
		t.Fatalf("build: %d %s", w.Code, w.Body)
	}
	if entries, _ := os.ReadDir(data); len(entries) > 0 {
		t.Errorf("downloaded without asking: %v", entries)
	}
}

func TestDrawingServerOnlyDraws(t *testing.T) {
	var reports []DrawReport
	f := setupWith(t, func(c *Config, dir string) {
		c.Drawn = func(r DrawReport) { reports = append(reports, r) }
		os.MkdirAll(filepath.Join(dir, "site"), 0o755)
		os.WriteFile(filepath.Join(dir, "site", "site.yml"), []byte("pages: [b.md]\n"), 0o644)
		os.WriteFile(filepath.Join(dir, "b.md"), []byte("```mermaid\ngraph TD; A-->B\n```\n"), 0o644)
	})
	expect(t, "diagrams without sign-in", f.do("GET", "/api/site/diagrams", ""), http.StatusUnauthorized, "unauthorized")
	expect(t, "report without sign-in", f.do("POST", "/api/site/drawn", `{"drawn":1}`), http.StatusUnauthorized, "unauthorized")
	f.signIn()

	// Nothing else of the app: no reading, writing or deleting files, no build.
	for _, c := range []struct{ method, target, body string }{
		{"GET", "/api/tree", ""},
		{"GET", "/api/file?path=a.md", ""},
		{"GET", "/api/asset?path=s.txt", ""},
		{"PUT", "/api/file", `{"path":"a.md","content":"x"}`},
		{"POST", "/api/file", `{"path":"c.md"}`},
		{"DELETE", "/api/file", `{"path":"a.md"}`},
		{"GET", "/api/site", ""},
		{"PUT", "/api/site", `{"siteMap":{"pages":[{"page":"a.md"}]}}`},
		{"POST", "/api/site/build", `{"allowDownload":true}`},
		{"POST", "/api/pdf", `{}`},
		{"GET", "/api/history?path=a.md", ""},
	} {
		expect(t, c.method+" "+c.target, f.do(c.method, c.target, c.body), http.StatusNotFound, "not_found")
	}
	if data, _ := os.ReadFile(filepath.Join(f.dir, "a.md")); string(data) != "hello\n" {
		t.Errorf("a.md changed: %q", data)
	}

	w := f.do("GET", "/api/site/diagrams", "")
	var list struct{ Diagrams []hugosite.Drawing }
	json.Unmarshal(w.Body.Bytes(), &list)
	if len(list.Diagrams) != 1 {
		t.Fatalf("diagrams: %d %s", w.Code, w.Body)
	}
	data, _ := json.Marshal(map[string]string{"key": list.Diagrams[0].Key, "svg": `<svg><script>x</script></svg>`})
	expect(t, "a script", f.do("PUT", "/api/site/diagram", string(data)), http.StatusUnprocessableEntity, "bad_svg")

	expect(t, "a report too big", f.do("POST", "/api/site/drawn", `{"error":"`+strings.Repeat("x", 2<<20)+`"}`), http.StatusRequestEntityTooLarge, "too_large")
	for _, body := range []string{`{"drawn":1,"failed":[{"kind":"mermaid","path":"b.md","reason":"bad"}]}`, `{"drawn":9}`} {
		if w := f.do("POST", "/api/site/drawn", body); w.Code != http.StatusNoContent {
			t.Fatalf("report: %d %s", w.Code, w.Body)
		}
	}
	if len(reports) != 1 || reports[0].Drawn != 1 || reports[0].Failed[0].Path != "b.md" {
		t.Errorf("reports: %+v", reports)
	}
}

func TestAppHasNoDrawingReport(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	expect(t, "report", f.do("POST", "/api/site/drawn", `{"drawn":1}`), http.StatusNotFound, "not_found")
}

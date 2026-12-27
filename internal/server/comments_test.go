package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/r2b1d1/verso/internal/comments"
)

func TestComments(t *testing.T) {
	data := t.TempDir()
	var store *comments.Store
	f := setupWith(t, func(c *Config, dir string) {
		store = comments.New(data, dir)
		c.Comments = store
	})
	f.signIn()

	w := f.do("POST", "/api/comments", `{"path":"a.md","heading":"risks","title":"Risks","text":"say more"}`)
	var added comments.Comment
	if json.Unmarshal(w.Body.Bytes(), &added); w.Code != http.StatusCreated || added.ID == "" {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	var got struct {
		Comments []comments.Comment
		Enabled  bool
	}
	json.Unmarshal(f.do("GET", "/api/comments", "").Body.Bytes(), &got)
	if !got.Enabled || len(got.Comments) != 1 || got.Comments[0] != added {
		t.Fatalf("get: %+v", got)
	}

	if _, err := store.Add(comments.Comment{Path: "gone.md", Text: "on another file"}); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(f.do("GET", "/api/comments", "").Body.Bytes(), &got)
	if len(got.Comments) != 2 {
		t.Fatalf("every file: %+v", got)
	}

	expect(t, "outside the folder", f.do("POST", "/api/comments", `{"path":"../a.md","text":"x"}`), http.StatusForbidden, "forbidden")
	expect(t, "missing file", f.do("POST", "/api/comments", `{"path":"none.md","text":"x"}`), http.StatusNotFound, "not_found")
	expect(t, "empty", f.do("POST", "/api/comments", `{"path":"a.md","text":"  "}`), http.StatusBadRequest, "bad_request")
	expect(t, "extra field", f.do("POST", "/api/comments", `{"path":"a.md","text":"x","id":"mine"}`), http.StatusBadRequest, "bad_request")
	expect(t, "not from the page", f.do("POST", "/api/comments", `{"path":"a.md","text":"x"}`, func(r *http.Request) { r.Header.Del(writeHeader) }), http.StatusForbidden, "forbidden")
	expect(t, "another site", f.do("DELETE", "/api/comments", `{"id":"`+added.ID+`"}`, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }), http.StatusForbidden, "forbidden")

	cookie := f.cookie
	f.cookie = nil
	expect(t, "no session", f.do("GET", "/api/comments", ""), http.StatusUnauthorized, "unauthorized")
	f.cookie = cookie

	if w := f.do("DELETE", "/api/comments", `{"id":"`+added.ID+`"}`); w.Code != http.StatusNoContent {
		t.Fatalf("resolve: %d %s", w.Code, w.Body)
	}
	expect(t, "gone", f.do("DELETE", "/api/comments", `{"id":"`+added.ID+`"}`), http.StatusNotFound, "not_found")
}

func TestCommentsWithoutADataFolder(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	w := f.do("GET", "/api/comments", "")
	if w.Code != http.StatusOK || w.Body.String() != "{\"comments\":[],\"enabled\":false}\n" {
		t.Errorf("get: %d %s", w.Code, w.Body)
	}
	expect(t, "add", f.do("POST", "/api/comments", `{"path":"a.md","text":"x"}`), http.StatusNotFound, "not_found")
}

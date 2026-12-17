package server

import "testing"

func TestDocumentLang(t *testing.T) {
	for content, want := range map[string]string{
		"---\ntitle: x\nlang: fr\n---\ntext": "fr",
		"---\nlang: \"ar-TN\"\n---\n":        "ar-TN",
		"lang: fr\n":                         "",
		"---\ntitle: x\n---\nlang: fr\n":     "",
		"---\nlang: fr\n":                    "",
	} {
		if got := documentLang(content); got != want {
			t.Errorf("%q: %q, want %q", content, got, want)
		}
	}
}

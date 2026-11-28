package main

import (
	"io"
	"testing"
)

func TestParse(t *testing.T) {
	ok := []struct {
		args []string
		want options
	}{
		{nil, options{dir: "."}},
		{[]string{"docs"}, options{dir: "docs", dirGiven: true}},
		{[]string{"--port", "8080", "docs"}, options{dir: "docs", dirGiven: true, port: 8080}},
		{[]string{"docs", "--no-open", "--remote-images"}, options{dir: "docs", dirGiven: true, noOpen: true, remoteImages: true}},
		{[]string{"--", "-odd"}, options{dir: "-odd", dirGiven: true}},
		{[]string{"--pick"}, options{dir: ".", pick: true}},
		{[]string{"--version"}, options{dir: ".", version: true}},
	}
	for _, c := range ok {
		got, err := parse(c.args, io.Discard)
		if err != nil || got != c.want {
			t.Errorf("parse(%q) = %+v, %v", c.args, got, err)
		}
	}
	for _, args := range [][]string{{"a", "b"}, {"--port", "70000"}, {"--port", "-1"}, {"--nope"}, {"a", "--nope"}, {""}, {"--", "a", "--no-open"}} {
		if _, err := parse(args, io.Discard); err == nil {
			t.Errorf("parse(%q) succeeded", args)
		}
	}
}

func TestNeedsPicker(t *testing.T) {
	cases := []struct {
		name        string
		o           options
		ownsConsole bool
		want        bool
	}{
		{"terminal, no directory", options{}, false, false},
		{"double click", options{}, true, true},
		{"folder dropped on the exe", options{dirGiven: true}, true, false},
		{"asked for", options{pick: true}, false, true},
		{"asked for with a start folder", options{pick: true, dirGiven: true}, false, true},
	}
	for _, c := range cases {
		if got := needsPicker(c.o, c.ownsConsole); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Every flag belongs to a command or is used alone, so that a new flag is not
// left out of the scripts.
func TestCompletionCoversEveryFlag(t *testing.T) {
	covered := slices.Clone(standalone)
	for _, m := range modes() {
		covered = append(covered, m.flags...)
		for _, trigger := range m.triggers {
			if !slices.Contains(m.flags, trigger) {
				t.Errorf("%s: trigger %s is not one of its flags", m.name, trigger)
			}
		}
	}
	for _, s := range specs() {
		if !slices.Contains(covered, s.name) {
			t.Errorf("--%s is in no command of completion.go", s.name)
		}
	}
	for _, name := range covered {
		if !slices.ContainsFunc(specs(), func(s spec) bool { return s.name == name }) {
			t.Errorf("completion.go names --%s, which is not a flag", name)
		}
	}
}

func TestCompletionScripts(t *testing.T) {
	for _, shell := range shells {
		script, err := completionScript(shell)
		if err != nil || script == "" {
			t.Fatalf("%s: %v", shell, err)
		}
		for _, s := range specs() {
			if !strings.Contains(script, s.name) {
				t.Errorf("%s: no --%s", shell, s.name)
			}
		}
		for _, theme := range []string{"book", "hextra", "hudocs", "lotusdocs"} {
			if !strings.Contains(script, theme) {
				t.Errorf("%s: no theme %s", shell, theme)
			}
		}
		if !strings.Contains(script, "verso --completion "+shell) {
			t.Errorf("%s: it does not say how to load it", shell)
		}
	}
	if _, err := completionScript("tcsh"); err == nil {
		t.Error("an unknown shell")
	}
}

// The scripts are syntax-checked by the shells that are installed.
func TestCompletionSyntax(t *testing.T) {
	checks := map[string][]string{
		"bash":       {"bash", "-n"},
		"zsh":        {"zsh", "-n"},
		"fish":       {"fish", "--no-execute"},
		"powershell": nil,
	}
	for shell, command := range checks {
		if command == nil {
			continue
		}
		if _, err := exec.LookPath(command[0]); err != nil {
			t.Logf("%s is not installed: its script was not checked", shell)
			continue
		}
		script, _ := completionScript(shell)
		file := filepath.Join(t.TempDir(), "verso."+shell)
		if err := os.WriteFile(file, []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(command[0], append(command[1:], file)...).CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", shell, err, out)
		}
	}
}

// bash is run for real: the function is called as the shell would, and what it offers is read back.
func TestBashCompletes(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not installed")
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	script, _ := completionScript("bash")
	harness := script + `
cd "$1"
try() { COMP_WORDS=("$@"); COMP_CWORD=$((${#COMP_WORDS[@]}-1)); COMPREPLY=(); _verso; echo "${COMPREPLY[*]}"; }
try verso --b
try verso --build --
try verso --theme h
try verso --theme = h
try verso --remove-theme ""
try verso --install-hugo ""
try verso --completion ""
try verso ""
try verso --port ""
`
	out, err := exec.Command("bash", "-c", harness, "bash", dir).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	want := []string{
		"--base-url --browser --build",
		"--build --allow-download --quiet --out --base-url --strict --theme --browser",
		"hextra hudocs",
		"hextra hudocs",
		"book hextra hudocs lotusdocs all",
		"",
		"bash zsh fish powershell",
		"alpha",
		"",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

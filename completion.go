package main

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/r2b1d1/verso/internal/hugo"
	"github.com/r2b1d1/verso/internal/hugosite"
)

// shells are the shells verso prints a completion script for.
var shells = []string{"bash", "zsh", "fish", "powershell"}

// A mode is a kind of command: the flags of one do not go with the others.
// Once a flag that starts a mode is typed, only that mode's flags are offered.
type mode struct {
	name     string
	triggers []string // flags that start the mode
	flags    []string // flags offered once it has started
	dirs     bool     // a directory may follow
}

// modes follows checkMode: what is allowed with what.
func modes() []mode {
	return []mode{
		{"build", append([]string{"build"}, buildFlags...), append([]string{"build", "allow-download", "quiet"}, buildFlags...), true},
		{"install", []string{"install-hugo"}, []string{"install-hugo", "allow-download"}, false},
		{"comments", []string{"comments"}, []string{"comments", "quiet"}, true},
		{"remove", []string{"remove-hugo", "remove-theme", "yes"}, []string{"remove-hugo", "remove-theme", "yes"}, false},
		{"serve", serverFlags, append([]string{"quiet"}, serverFlags...), true},
	}
}

// standalone flags are used alone.
var standalone = []string{"version", "completion"}

// spec describes one flag for a script.
type spec struct {
	name   string
	usage  string
	value  string   // the placeholder of a flag that takes a value; "" for one that does not
	values []string // the values to offer, if a fixed list
	dir    bool     // the value is a folder
}

// specs lists the flags, in name order, with what to offer for their values.
func specs() []spec {
	var o options
	fs := newFlagSet(&o, io.Discard)
	themes := hugosite.ThemeNames()
	var list []spec
	fs.VisitAll(func(f *flag.Flag) {
		name, usage := flag.UnquoteUsage(f)
		s := spec{name: f.Name, usage: firstSentence(usage)}
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !b.IsBoolFlag() {
			s.value = name
			switch f.Name {
			case "theme":
				s.values = themes
			case "remove-theme":
				s.values = append(slices.Clone(themes), hugo.AllThemes)
			case "browser":
				s.values = []string{"none"}
			case "completion":
				s.values = shells
			case "out":
				s.dir = true
			}
		}
		list = append(list, s)
	})
	return list
}

// firstSentence shortens a usage text to what a menu can show.
func firstSentence(usage string) string {
	if i := strings.Index(usage, " (default"); i > 0 {
		usage = usage[:i]
	}
	if i := strings.Index(usage, ", after asking"); i > 0 {
		usage = usage[:i]
	}
	return usage
}

// completionScript returns the script for shell.
func completionScript(shell string) (string, error) {
	var b strings.Builder
	switch shell {
	case "bash":
		bashScript(&b)
	case "zsh":
		zshScript(&b)
	case "fish":
		fishScript(&b)
	case "powershell":
		powershellScript(&b)
	default:
		return "", fmt.Errorf("unknown shell %q: choose one of %s", shell, strings.Join(shells, ", "))
	}
	return b.String(), nil
}

func dashed(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = "--" + n
	}
	return out
}

func words(names []string) string { return strings.Join(dashed(names), " ") }

func allNames(list []spec) []string {
	names := make([]string, len(list))
	for i, s := range list {
		names[i] = s.name
	}
	return names
}

func bashScript(b *strings.Builder) {
	list := specs()
	fmt.Fprint(b, "# bash completion for verso. Load it with:  source <(verso --completion bash)\n")
	fmt.Fprint(b, "_verso() {\n  local cur=\"${COMP_WORDS[COMP_CWORD]}\" prev=\"\" mode=all i w flag\n")
	fmt.Fprint(b, "  # '=' splits words in bash: put --flag=value back together.\n")
	fmt.Fprint(b, "  if [[ $cur == = ]]; then cur=''; fi\n")
	fmt.Fprint(b, "  if [[ ${COMP_WORDS[COMP_CWORD-1]} == = ]]; then flag=${COMP_WORDS[COMP_CWORD-2]}; else flag=${COMP_WORDS[COMP_CWORD-1]}; fi\n")
	fmt.Fprint(b, "  # A flag that takes a value.\n  flag=${flag#-}; flag=${flag#-}\n  case $flag in\n")
	for _, s := range list {
		if s.value == "" {
			continue
		}
		switch {
		case len(s.values) > 0:
			fmt.Fprintf(b, "    %s) COMPREPLY=($(compgen -W %q -- \"$cur\")); return ;;\n", s.name, strings.Join(s.values, " "))
		case s.dir:
			fmt.Fprintf(b, "    %s) compopt -o filenames 2>/dev/null; COMPREPLY=($(compgen -d -- \"$cur\")); return ;;\n", s.name)
		default:
			fmt.Fprintf(b, "    %s) return ;;\n", s.name)
		}
	}
	fmt.Fprint(b, "  esac\n")
	fmt.Fprint(b, "  for ((i = 1; i < COMP_CWORD; i++)); do\n    w=${COMP_WORDS[i]}; w=${w#-}; w=${w#-}\n    case $w in\n")
	for _, m := range modes() {
		fmt.Fprintf(b, "      %s) mode=%s ;;\n", strings.Join(m.triggers, "|"), m.name)
	}
	fmt.Fprint(b, "      "+strings.Join(standalone, "|")+") return ;;\n    esac\n  done\n")
	fmt.Fprint(b, "  # The flag being typed: only those of the command so far.\n  if [[ $cur == -* ]]; then\n    local opts\n    case $mode in\n")
	for _, m := range modes() {
		fmt.Fprintf(b, "      %s) opts=%q ;;\n", m.name, words(m.flags))
	}
	fmt.Fprintf(b, "      *) opts=%q ;;\n    esac\n", words(allNames(list)))
	fmt.Fprint(b, "    COMPREPLY=($(compgen -W \"$opts\" -- \"$cur\"))\n    return\n  fi\n")
	fmt.Fprint(b, "  # Otherwise a directory, for the commands that take one.\n  case $mode in\n    install|remove) ;;\n    *) compopt -o filenames 2>/dev/null; COMPREPLY=($(compgen -d -- \"$cur\")) ;;\n  esac\n}\n")
	fmt.Fprint(b, "complete -o nosort -F _verso verso 2>/dev/null || complete -F _verso verso\n")
}

func zshEscape(s string) string {
	r := strings.NewReplacer(`'`, `'\''`, `[`, `\[`, `]`, `\]`, `:`, `\:`)
	return r.Replace(s)
}

func zshScript(b *strings.Builder) {
	list := specs()
	byName := map[string]spec{}
	for _, s := range list {
		byName[s.name] = s
	}
	arg := func(s spec) string {
		if s.value == "" {
			return fmt.Sprintf("'--%s[%s]'", s.name, zshEscape(s.usage))
		}
		action := " "
		switch {
		case len(s.values) > 0:
			action = "(" + strings.Join(s.values, " ") + ")"
		case s.dir:
			action = "_files -/"
		}
		return fmt.Sprintf("'--%s=[%s]:%s:%s'", s.name, zshEscape(s.usage), zshEscape(s.value), action)
	}
	fmt.Fprint(b, "#compdef verso\n# zsh completion for verso. Load it with:  source <(verso --completion zsh)\n")
	fmt.Fprint(b, "_verso() {\n  local mode=all w\n  local -a flags\n  for w in ${words[2,CURRENT-1]}; do\n    w=${w#-}; w=${w#-}; w=${w%%=*}\n    case $w in\n")
	for _, m := range modes() {
		fmt.Fprintf(b, "      %s) mode=%s ;;\n", strings.Join(m.triggers, "|"), m.name)
	}
	fmt.Fprint(b, "    esac\n  done\n  case $mode in\n")
	for _, m := range modes() {
		fmt.Fprintf(b, "    %s) flags=(", m.name)
		for i, n := range m.flags {
			if i > 0 {
				b.WriteString(" ")
			}
			b.WriteString(arg(byName[n]))
		}
		b.WriteString(") ;;\n")
	}
	b.WriteString("    *) flags=(")
	for i, s := range list {
		if i > 0 {
			b.WriteString(" ")
		}
		b.WriteString(arg(s))
	}
	b.WriteString(") ;;\n  esac\n")
	fmt.Fprint(b, "  case $mode in\n    install|remove) _arguments -s $flags ;;\n    *) _arguments -s $flags '*:directory:_files -/' ;;\n  esac\n}\n")
	fmt.Fprint(b, "if [[ ${funcstack[1]} == _verso ]]; then _verso \"$@\"; else compdef _verso verso; fi\n")
}

func fishQuote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

func fishScript(b *strings.Builder) {
	list := specs()
	fmt.Fprint(b, "# fish completion for verso. Load it with:  verso --completion fish | source\n")
	fmt.Fprint(b, "complete -c verso -f\n")
	fmt.Fprint(b, "function __verso_mode\n  set -l mode all\n  for w in (commandline -opc)[2..-1]\n    set w (string replace -r '^--?' '' -- $w | string replace -r '=.*' '')\n    switch $w\n")
	for _, m := range modes() {
		fmt.Fprintf(b, "      case %s\n        set mode %s\n", strings.Join(m.triggers, " "), m.name)
	}
	fmt.Fprint(b, "    end\n  end\n  echo $mode\nend\n")
	fmt.Fprint(b, "function __verso_offers\n  set -l mode (__verso_mode)\n  switch $mode\n")
	for _, m := range modes() {
		fmt.Fprintf(b, "    case %s\n      contains -- $argv[1] %s\n", m.name, strings.Join(m.flags, " "))
	}
	fmt.Fprint(b, "    case '*'\n      return 0\n  end\nend\n")
	fmt.Fprint(b, "function __verso_takes_directory\n  not contains -- (__verso_mode) install remove\nend\n")
	for _, s := range list {
		line := fmt.Sprintf("complete -c verso -l %s -n '__verso_offers %s' -d %s", s.name, s.name, fishQuote(s.usage))
		switch {
		case len(s.values) > 0:
			line += " -x -a " + fishQuote(strings.Join(s.values, " "))
		case s.dir:
			line += " -r -a '(__fish_complete_directories)'"
		case s.value != "":
			line += " -x"
		}
		b.WriteString(line + "\n")
	}
	fmt.Fprint(b, "complete -c verso -n '__verso_takes_directory' -a '(__fish_complete_directories)'\n")
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func powershellScript(b *strings.Builder) {
	list := specs()
	fmt.Fprint(b, "# PowerShell completion for verso. Load it with:  verso --completion powershell | Out-String | Invoke-Expression\n")
	fmt.Fprint(b, "Register-ArgumentCompleter -Native -CommandName verso, verso.exe -ScriptBlock {\n  param($wordToComplete, $commandAst, $cursorPosition)\n")
	fmt.Fprint(b, "  $usage = @{\n")
	for _, s := range list {
		fmt.Fprintf(b, "    %s = %s\n", psQuote(s.name), psQuote(s.usage))
	}
	fmt.Fprint(b, "  }\n  $values = @{\n")
	for _, s := range list {
		if len(s.values) > 0 {
			q := make([]string, len(s.values))
			for i, v := range s.values {
				q[i] = psQuote(v)
			}
			fmt.Fprintf(b, "    %s = @(%s)\n", psQuote(s.name), strings.Join(q, ", "))
		}
	}
	fmt.Fprint(b, "  }\n  $takesValue = @(")
	var takes, dirs []string
	for _, s := range list {
		if s.value != "" {
			takes = append(takes, psQuote(s.name))
		}
		if s.dir {
			dirs = append(dirs, psQuote(s.name))
		}
	}
	fmt.Fprintf(b, "%s)\n  $dirFlags = @(%s)\n", strings.Join(takes, ", "), strings.Join(dirs, ", "))
	fmt.Fprint(b, "  $modes = @{\n")
	for _, m := range modes() {
		quoted := func(names []string) string {
			q := make([]string, len(names))
			for i, n := range names {
				q[i] = psQuote(n)
			}
			return strings.Join(q, ", ")
		}
		fmt.Fprintf(b, "    %s = @{ triggers = @(%s); flags = @(%s); dirs = $%t }\n", m.name, quoted(m.triggers), quoted(m.flags), m.dirs)
	}
	fmt.Fprint(b, "  }\n")
	fmt.Fprintf(b, "  $all = @(%s)\n", strings.Join(func() []string {
		q := []string{}
		for _, s := range list {
			q = append(q, psQuote(s.name))
		}
		return q
	}(), ", "))
	fmt.Fprint(b, `  $words = @($commandAst.CommandElements | Select-Object -Skip 1 | ForEach-Object { $_.ToString() })
  if ($wordToComplete -ne '' -and $words.Count -gt 0) { $words = $words[0..($words.Count - 2)] }
  $mode = $null
  foreach ($w in $words) {
    $name = ($w -replace '^--?', '') -replace '=.*', ''
    if ($name -in 'version', 'completion') { return }
    foreach ($key in $modes.Keys) { if ($name -in $modes[$key].triggers) { $mode = $key } }
  }
  $previous = if ($words.Count -gt 0) { ($words[-1] -replace '^--?', '') } else { '' }
  if ($wordToComplete -notlike '-*' -and $previous -in $takesValue -and $words[-1] -like '-*') {
    if ($previous -in $dirFlags) { Get-ChildItem -Directory -Name "$wordToComplete*" | ForEach-Object { [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_) }; return }
    $values[$previous] | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object { [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_) }
    return
  }
  if ($wordToComplete -like '-*') {
    $offer = if ($mode) { $modes[$mode].flags } else { $all }
    $offer | Where-Object { "--$_" -like "$wordToComplete*" } | ForEach-Object { [System.Management.Automation.CompletionResult]::new("--$_", "--$_", 'ParameterName', $usage[$_]) }
    return
  }
  if (-not $mode -or $modes[$mode].dirs) {
    Get-ChildItem -Directory -Name "$wordToComplete*" | ForEach-Object { [System.Management.Automation.CompletionResult]::new($_, $_, 'ProviderContainer', $_) }
  }
}
`)
}

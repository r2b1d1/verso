package hugosite

import (
	"path"
	"regexp"
	"strings"

	"github.com/r2b1d1/verso/internal/workspace"
)

// The same rules as the app (web/src/editor/markdown.js): a YAML (---) or TOML
// (+++) block at the very start, closed by the same fence or "...", with the
// blank lines after it.
var (
	yamlBlock = regexp.MustCompile(`^---[ \t]*\n((?:[^\n]*\n)*?)(?:---|\.\.\.)[ \t]*(?:\n(?:[ \t]*\n)*|$)`)
	tomlBlock = regexp.MustCompile(`^\+\+\+[ \t]*\n((?:[^\n]*\n)*?)(?:\+\+\+|\.\.\.)[ \t]*(?:\n(?:[ \t]*\n)*|$)`)
	// "key:" of YAML, or "key =" and "[table]" of TOML.
	setting = regexp.MustCompile(`^(?:[\w"'][^:\n]*:(?:[ \t]|$)|[\w."'-]+[ \t]*=|\[)`)
	draft   = regexp.MustCompile(`(?m)^draft[ \t]*[:=][ \t]*["']?true["']?[ \t]*$`)
)

// splitFront returns the frontmatter and the rest of the text.
func splitFront(text string) (front, body string) {
	m := yamlBlock.FindStringSubmatch(text)
	if m == nil {
		m = tomlBlock.FindStringSubmatch(text)
	}
	if m == nil {
		return "", text
	}
	whole, inside := m[0], m[1]
	// A divider at the start of a file looks the same, so a block that begins
	// with a blank line counts only if its first real line is a setting.
	if inside != "" && strings.TrimLeft(strings.SplitN(inside, "\n", 2)[0], " \t") == "" {
		first := ""
		for line := range strings.SplitSeq(inside, "\n") {
			if t := strings.TrimSpace(line); t != "" && !strings.HasPrefix(t, "#") {
				first = line
				break
			}
		}
		if first == "" || !setting.MatchString(first) {
			return "", text
		}
	}
	return whole, text[len(whole):]
}

// isDraft reports whether the frontmatter says "draft: true" (or "draft = true").
func isDraft(front string) bool {
	return draft.MatchString(front)
}

// draftHead is how much of a document Drafts reads: frontmatter comes first.
const draftHead = 64 << 10

// Drafts lists the markdown documents of the folder whose frontmatter says
// "draft: true": a build leaves them out, so the app marks them.
func Drafts(ws *workspace.Workspace) ([]string, error) {
	tree, err := ws.Tree()
	if err != nil {
		return nil, err
	}
	found := []string{}
	var walk func([]*workspace.Node)
	walk = func(nodes []*workspace.Node) {
		for _, n := range nodes {
			switch {
			case n.Dir:
				walk(n.Children)
			case strings.EqualFold(path.Ext(n.Name), ".md"):
				if head, err := ws.Head(n.Path, draftHead); err == nil {
					if front, _ := splitFront(head); isDraft(front) {
						found = append(found, n.Path)
					}
				}
			}
		}
	}
	walk(tree.Children)
	return found, nil
}

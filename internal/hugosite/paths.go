package hugosite

import (
	"net/url"
	"path"
	"regexp"
	"strings"
)

var scheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// isRemote reports whether an address points elsewhere: another scheme or host.
func isRemote(href string) bool {
	return scheme.MatchString(href) || strings.HasPrefix(href, "//")
}

// localPath returns the folder path that href, written in the document at
// docPath, points to, as the app does (web/src/editor/paths.js). It is "" for
// addresses elsewhere or outside the folder.
func localPath(docPath, href string) string {
	if href == "" || isRemote(href) {
		return ""
	}
	local := href
	if i := strings.IndexAny(local, "?#"); i >= 0 {
		local = local[:i]
	}
	if decoded, err := url.PathUnescape(local); err == nil {
		local = decoded
	}
	var parts []string
	if !strings.HasPrefix(local, "/") {
		if dir := path.Dir(docPath); dir != "." {
			parts = strings.Split(dir, "/")
		}
	}
	for part := range strings.SplitSeq(local, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(parts) == 0 {
				return ""
			}
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/")
}

// pageURL is the folder a document is published as: "guide/setup/" for
// guide/setup.md, "guide/" for guide/index.md or guide/README.md, "" for the top.
func pageURL(src string, isIndex bool) string {
	dir := path.Dir(src)
	if dir == "." {
		dir = ""
	} else {
		dir += "/"
	}
	if isIndex {
		return dir
	}
	return dir + strings.TrimSuffix(path.Base(src), path.Ext(src)) + "/"
}

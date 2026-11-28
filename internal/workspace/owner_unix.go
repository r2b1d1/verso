//go:build unix

package workspace

import (
	"io/fs"
	"os"
	"syscall"
)

// keepOwner gives a replacement file the owner and group of the file it
// replaces. It is best effort: only root can give a file away, and others can
// set only a group they belong to.
func keepOwner(root *os.Root, name string, old fs.FileInfo) {
	if st, ok := old.Sys().(*syscall.Stat_t); ok {
		if err := root.Lchown(name, int(st.Uid), int(st.Gid)); err != nil {
			root.Lchown(name, -1, int(st.Gid))
		}
	}
}

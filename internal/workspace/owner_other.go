//go:build !unix

package workspace

import (
	"io/fs"
	"os"
)

// keepOwner does nothing: a new file takes its permissions from its folder.
func keepOwner(*os.Root, string, fs.FileInfo) {}

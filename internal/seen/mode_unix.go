//go:build !windows

package seen

func isUnsupported(error) bool { return false }

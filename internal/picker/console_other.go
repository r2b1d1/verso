//go:build !windows

package picker

// OwnsConsole is only meaningful on Windows.
func OwnsConsole() bool { return false }

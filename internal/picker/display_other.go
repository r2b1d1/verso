//go:build !linux

package picker

// checkDisplay: the dialogs of Windows and macOS need no check.
func checkDisplay() error { return nil }

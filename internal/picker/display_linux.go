package picker

import (
	"errors"
	"os"
)

// checkDisplay reports why no dialog can be shown. Without a display the dialog
// program fails the same way as when the user closes it, so it is checked first.
func checkDisplay() error {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return errors.New("there is no graphical display; give the folder as an argument instead")
	}
	return nil
}

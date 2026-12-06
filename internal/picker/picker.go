// Package picker shows the few desktop dialogs verso needs.
package picker

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ncruces/zenity"
)

const title = "verso"

// Folder asks the user for a folder, starting at start. The result is false
// when the user cancels. On Linux this needs zenity or a compatible program.
func Folder(start string) (string, bool, error) {
	if err := checkDisplay(); err != nil {
		return "", false, fmt.Errorf("cannot show the folder dialog: %w", err)
	}
	options := []zenity.Option{zenity.Title("verso: choose a folder to edit"), zenity.Directory()}
	if abs, err := filepath.Abs(start); err == nil {
		// A trailing separator opens the folder itself rather than its parent.
		options = append(options, zenity.Filename(abs+string(os.PathSeparator)))
	}
	dir, err := zenity.SelectFile(options...)
	switch {
	case errors.Is(err, zenity.ErrCanceled):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("cannot show the folder dialog: %w", err)
	}
	return dir, true, nil
}

// Error shows message in a dialog. It is best effort: the caller also prints it.
func Error(message string) {
	zenity.Error(message, zenity.Title(title))
}

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// oldDataFolder is what the data folder was called when the program was named mdtap.
const oldDataFolder = ".mdtap"

// moveOldDataDir renames the data folder of the old name to the new one, once,
// so that downloads and the certificate are kept. It does nothing when the new
// folder exists, or when the old one is not a plain folder (a link is left
// alone), and never overwrites anything.
func moveOldDataDir(home string, notice io.Writer) error {
	old, now := filepath.Join(home, oldDataFolder), filepath.Join(home, dataFolder)
	info, err := os.Lstat(old)
	if err != nil || !info.IsDir() {
		return nil
	}
	if _, err := os.Lstat(now); err == nil {
		return nil
	}
	if err := os.Rename(old, now); err != nil {
		return fmt.Errorf("cannot move your %s folder to %s: %w", oldDataFolder, dataFolder, err)
	}
	fmt.Fprintf(notice, "verso: moved %s to %s, the new name of the folder it keeps in your home directory\n", old, now)
	return nil
}

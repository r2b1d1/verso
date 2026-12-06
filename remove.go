package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/r2b1d1/verso/internal/hugo"
)

// removeDownloads lists what --remove-hugo and --remove-theme would delete and,
// once the user agrees, deletes it. Without a terminal it refuses unless yes
// says so already.
func removeDownloads(o options, in *hugo.Installer, interactive bool, stdin io.Reader, stdout io.Writer) error {
	var items []hugo.Installed
	if o.removeHugo {
		found, err := in.InstalledHugo()
		if err != nil {
			return err
		}
		if len(found) == 0 {
			fmt.Fprintln(stdout, "Hugo is not downloaded: nothing to remove.")
		}
		items = append(items, found...)
	}
	if o.removeTheme != "" {
		found, err := in.InstalledThemes(o.removeTheme)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			if o.removeTheme == hugo.AllThemes {
				fmt.Fprintln(stdout, "No theme is downloaded: nothing to remove.")
			} else {
				fmt.Fprintf(stdout, "The theme %s is not downloaded: nothing to remove.\n", o.removeTheme)
			}
		}
		items = append(items, found...)
	}
	if len(items) == 0 {
		return nil
	}

	fmt.Fprintln(stdout, "verso would remove")
	var total int64
	for _, item := range items {
		fmt.Fprintf(stdout, "  %s (%s)\n  from %s\n", item.Label, fileSize(item.Size), item.Folder)
		total += item.Size
	}
	fmt.Fprintln(stdout, "Building a site needs them downloaded again, after asking.")
	switch {
	case o.yes:
	case !interactive:
		return errors.New("not removing without asking: run in a terminal, or add --yes")
	default:
		fmt.Fprint(stdout, "Remove it? [y/N] ")
		if !agreed(stdin) {
			fmt.Fprintln(stdout, "Nothing was removed.")
			return nil
		}
	}
	for _, item := range items {
		if err := in.Remove(item); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Removed %s.\n", item.Label)
	}
	fmt.Fprintf(stdout, "%s freed.\n", fileSize(total))
	return nil
}

// existingDataDir is verso's folder in the home directory, which removing
// something must not create.
func existingDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if err := moveOldDataDir(home, os.Stderr); err != nil {
		return "", err
	}
	return filepath.Join(home, dataFolder), nil
}

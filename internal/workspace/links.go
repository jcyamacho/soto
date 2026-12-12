package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// linkFiles creates a symbolic link in dir for every entry directly inside
// filesDir. It never replaces an existing file: it returns a warning for each
// destination that exists and is not that link.
func linkFiles(filesDir, dir string) (warnings []string, err error) {
	entries, err := os.ReadDir(filesDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		target := filepath.Join(filesDir, entry.Name())
		link := filepath.Join(dir, entry.Name())

		err := os.Symlink(target, link)
		if errors.Is(err, fs.ErrExist) {
			if current, readErr := os.Readlink(link); readErr != nil || current != target {
				warnings = append(warnings, fmt.Sprintf("%s exists, so soto did not link %s", link, target))
			}

			continue
		}

		if err != nil {
			return warnings, err
		}
	}

	return warnings, nil
}

// isProjectLink reports whether path is a symbolic link to an entry of
// filesDir, which is the kind of link that soto creates.
func isProjectLink(filesDir, path string) bool {
	target, err := os.Readlink(path)

	return err == nil && filepath.Dir(target) == filesDir
}

package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// linkFiles creates a symbolic link in dir for every entry directly inside
// filesDir. It never replaces an existing file. It returns the names of the
// entries whose destination exists and is not that link, also when it fails.
func linkFiles(filesDir, dir string) (skipped []string, err error) {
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
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return skipped, err
		}

		if err != nil && !linksTo(link, target) {
			skipped = append(skipped, entry.Name())
		}
	}

	return skipped, nil
}

func linksTo(link, target string) bool {
	current, err := os.Readlink(link)

	return err == nil && current == target
}

// isProjectLink reports whether path is a symbolic link to an entry of
// filesDir, which is the kind of link that soto creates.
func isProjectLink(filesDir, path string) bool {
	target, err := os.Readlink(path)

	return err == nil && filepath.Dir(target) == filesDir
}

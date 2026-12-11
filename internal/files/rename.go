package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Rename changes the name of an entry within its parent directory.
func Rename(root, source, name string) (string, error) {
	source, err := entryPath(source)
	if err != nil {
		return "", err
	}
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." ||
		(filepath.Separator == '\\' && strings.TrimRight(name, ". ") != name) {
		return "", errors.New("enter a single file or folder name")
	}
	if strings.EqualFold(name, ".git") || strings.EqualFold(filepath.Base(source), ".git") {
		return "", errors.New("cannot modify Git metadata")
	}
	parent, oldName := filepath.Dir(source), filepath.Base(source)
	destination := filepath.ToSlash(filepath.Join(parent, name))
	if oldName == name {
		return destination, nil
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	folder, err := dir.Open(parent)
	if err != nil {
		return "", err
	}
	defer folder.Close()
	if err := renameInDirectory(folder, oldName, name); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", errors.New("an entry with that name already exists")
		}
		return "", &os.LinkError{Op: "rename", Old: source, New: destination, Err: err}
	}
	return destination, nil
}

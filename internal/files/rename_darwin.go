package files

import (
	"os"

	"golang.org/x/sys/unix"
)

func renameInDirectory(parent *os.File, from, to string) error {
	fd := int(parent.Fd())
	return unix.RenameatxNp(fd, from, fd, to, unix.RENAME_EXCL)
}

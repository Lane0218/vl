//go:build !linux && !darwin && !windows

package files

import (
	"errors"
	"os"
)

func renameInDirectory(parent *os.File, from, to string) error {
	return errors.ErrUnsupported
}

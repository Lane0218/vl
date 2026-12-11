package files

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func renameInDirectory(parent *os.File, from, to string) error {
	oldName, err := windows.NewNTUnicodeString(from)
	if err != nil {
		return err
	}
	newName, err := windows.UTF16FromString(to)
	if err != nil || len(newName) > windows.MAX_PATH {
		return windows.ERROR_INVALID_NAME
	}
	dir := windows.Handle(parent.Fd())
	attrs := windows.OBJECT_ATTRIBUTES{
		RootDirectory: dir,
		ObjectName:    oldName,
		Attributes:    windows.OBJ_CASE_INSENSITIVE,
	}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	var file windows.Handle
	var status windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&file, windows.DELETE|windows.SYNCHRONIZE, &attrs, &status, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN,
		windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if err != nil {
		return err.(windows.NTStatus).Errno()
	}
	defer windows.CloseHandle(file)
	// FILE_RENAME_INFORMATION with ReplaceIfExists left clear.
	info := struct {
		replaceIfExists uint32
		rootDirectory   windows.Handle
		fileNameLength  uint32
		fileName        [windows.MAX_PATH]uint16
	}{rootDirectory: dir, fileNameLength: uint32((len(newName) - 1) * 2)}
	copy(info.fileName[:], newName)
	err = windows.NtSetInformationFile(file, &status, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), windows.FileRenameInformation)
	if code, ok := err.(windows.NTStatus); ok {
		return code.Errno()
	}
	return err
}

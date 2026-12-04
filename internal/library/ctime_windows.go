package library

import (
	"io/fs"
	"syscall"
)

// creationTimeMillis returns when the file was created (on Windows: when the
// video was downloaded), falling back to the modification time.
func creationTimeMillis(info fs.FileInfo) int64 {
	if d, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		return d.CreationTime.Nanoseconds() / 1e6
	}
	return info.ModTime().UnixMilli()
}

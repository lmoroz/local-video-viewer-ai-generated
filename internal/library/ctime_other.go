//go:build !windows

package library

import "io/fs"

// creationTimeMillis falls back to the modification time where the creation
// time is not portably available.
func creationTimeMillis(info fs.FileInfo) int64 { return info.ModTime().UnixMilli() }

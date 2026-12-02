//go:build !linux && !darwin && !windows

package vm

import "io/fs"

// sysAttrs leaves the attributes only the OS's stat has as they are: the
// access and change times are the modification time.
func sysAttrs(fi fs.FileInfo, a *fileAttrs) {}

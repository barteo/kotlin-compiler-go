package vm

import (
	"io/fs"
	"os"
	"syscall"
	"unsafe"
)

// canAccess reports whether a file exists and, for W_OK (2), isn't
// read-only, as the JDK asks on Windows.
func canAccess(path string, mode uint32) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	return mode&2 == 0 || fi.Mode().Perm()&0o200 != 0
}

var getDiskFreeSpaceEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

// diskSpace is the size (kind 0), free space (1) or space usable by the
// process (2) of the volume holding p, or 0.
func diskSpace(p string, kind int) int64 {
	name, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return 0
	}
	var avail, total, free uint64
	r, _, _ := getDiskFreeSpaceEx.Call(uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(&avail)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&free)))
	if r == 0 {
		return 0
	}
	switch kind {
	case 0:
		return int64(total)
	case 1:
		return int64(free)
	}
	return int64(avail)
}

// sysAttrs fills in the access and creation times Windows keeps.
func sysAttrs(fi fs.FileInfo, a *fileAttrs) {
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		a.acc = d.LastAccessTime.Nanoseconds()
		a.ctime = d.CreationTime.Nanoseconds()
	}
}

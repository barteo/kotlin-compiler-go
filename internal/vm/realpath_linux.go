package vm

import (
	"os"
	"strconv"
	"syscall"
)

// oPath is Linux's O_PATH, the same on every architecture Go supports
// there; package syscall lacks it.
const oPath = 0x200000

// realPath resolves a clean absolute path's symbolic links, as
// filepath.EvalSymlinks does, in three system calls whatever the path's
// depth: it opens the path for reference only and reads back the name
// the kernel gives the descriptor.
func realPath(a string) (string, bool) {
	fd, err := syscall.Open(a, oPath|syscall.O_CLOEXEC, 0)
	if err != nil {
		return "", false
	}
	defer syscall.Close(fd)
	r, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(fd))
	if err != nil || len(r) == 0 || r[0] != '/' {
		return evalSymlinks(a)
	}
	return r, true
}

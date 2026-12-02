//go:build unix

package vm

import "syscall"

// canAccess reports whether the process may access a file in mode, a
// mask of R_OK (4), W_OK (2) and X_OK (1), as File.canRead etc. ask.
func canAccess(path string, mode uint32) bool {
	return syscall.Access(path, mode) == nil
}

// diskSpace is the size (kind 0), free space (1) or space usable by the
// process (2) of the file system holding p, or 0.
func diskSpace(p string, kind int) int64 {
	var st syscall.Statfs_t
	if syscall.Statfs(p, &st) != nil {
		return 0
	}
	switch kind {
	case 0:
		return int64(st.Blocks) * int64(st.Bsize)
	case 1:
		return int64(st.Bfree) * int64(st.Bsize)
	}
	return int64(st.Bavail) * int64(st.Bsize)
}

package vm

import (
	"io/fs"
	"syscall"
)

// sysAttrs fills in the attributes of a file that only the OS's stat
// has: access and change times, device, inode and owner.
func sysAttrs(fi fs.FileInfo, a *fileAttrs) {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		a.acc = st.Atimespec.Sec*1e9 + st.Atimespec.Nsec
		a.ctime = st.Ctimespec.Sec*1e9 + st.Ctimespec.Nsec
		a.dev, a.ino = uint64(st.Dev), st.Ino
		a.uid, a.gid = st.Uid, st.Gid
	}
}

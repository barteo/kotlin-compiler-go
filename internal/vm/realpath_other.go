//go:build !linux

package vm

// realPath resolves a clean absolute path's symbolic links.
func realPath(a string) (string, bool) { return evalSymlinks(a) }

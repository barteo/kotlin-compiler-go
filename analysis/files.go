package analysis

import (
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// The libraries of a process share the jars and JDK images their class
// paths list: a file is opened and indexed once, and a class read from it
// is read and parsed once, whatever the number of libraries that list it,
// as the modules of a project list the same jars. A file is known by its
// path, size and modification time, so a library opened after a jar is
// rebuilt reads the new jar, and one opened before keeps the old one.
// Directories of classes aren't shared.
//
// A file stays open while a library that lists it does. When the last is
// closed, the file and the classes read from it are kept for the next
// library that lists it, as FileRetention says.

// FileRetention says which jars and JDK images that no open library lists
// are kept open, with the classes read from them.
type FileRetention struct {
	// Files is the most such files kept: past it, the file unused the
	// longest is closed. 0 closes a file with the last library that
	// lists it.
	Files int
	// Idle is how long such a file is kept; 0 keeps it until Files
	// closes it.
	Idle time.Duration
}

// DefaultFileRetention is the retention until SetFileRetention changes it.
var DefaultFileRetention = FileRetention(classpath.DefaultRetention)

// SetFileRetention sets which files that no open library lists are kept,
// closing those no longer kept.
func SetFileRetention(r FileRetention) {
	classpath.SetRetention(classpath.Retention(r))
}

// CloseUnusedFiles closes the jars and JDK images that no open library
// lists, and drops the classes read from them, as a language server may
// do when memory is short.
func CloseUnusedFiles() {
	classpath.CloseUnused()
}

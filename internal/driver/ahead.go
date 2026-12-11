package driver

import (
	"iter"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// ahead creates a compile's class files, empty, on a goroutine of its
// own while the sources are parsed and checked, so that code generation
// doesn't wait for the file system: creating a file can cost far more
// than writing it (on one ext4 disk, 140 µs against 4 µs), and a build
// that empties its output directory first, as a Gradle task does, has
// every class file to create: a quarter of a compile of 900 classes at
// -j 1, with the writers waiting for one another at the directory's
// lock.
//
// It is told the names it should expect (add): the classes the sources
// declare, once they are parsed, and, before that, those the last
// compile to the directory wrote, if Options.Libraries kept them, which
// has the lambdas' and continuations' classes too. The names are a
// guess, which nothing depends on: a class that isn't among them is
// created when it is written, as without ahead, and a file created for
// a class that the compile doesn't write is removed at the end (finish),
// as are all of them if the compile fails, with the directories made for
// them. A file that was there before is left as it is.
type ahead struct {
	outDir string
	queue  chan iter.Seq[string]
	stop   atomic.Bool // set by finish: the names left aren't created
	done   chan struct{}
	closed sync.Once // the queue
	once   sync.Once // finish

	// The goroutine's own until done is closed, then finish's.
	seen    map[string]bool // the names taken from the queue
	dirSeen map[string]bool
	files   []string // the files created, by path
	dirs    []string // the directories created, parents first
	took    time.Duration

	removed int // the files created that the compile didn't write
}

// startAhead starts creating class files under outDir.
func startAhead(outDir string) *ahead {
	a := &ahead{outDir: outDir, queue: make(chan iter.Seq[string], 4), done: make(chan struct{}),
		seen: map[string]bool{}, dirSeen: map[string]bool{}}
	go a.run()
	return a
}

// add queues classes to create, by internal name (a/b/C). It must not be
// called after finish.
func (a *ahead) add(names iter.Seq[string]) {
	a.queue <- names
}

// drain waits until the classes queued are created, or, after finish
// has begun, left out. No more may be queued.
func (a *ahead) drain() {
	a.closed.Do(func() { close(a.queue) })
	<-a.done
}

func (a *ahead) run() {
	defer close(a.done)
	for names := range a.queue {
		start := time.Now()
		for name := range names {
			if a.stop.Load() {
				break
			}
			if a.seen[name] {
				continue
			}
			a.seen[name] = true
			path, err := classFilePath(a.outDir, name)
			if err != nil || !a.mkdir(filepath.Dir(path)) {
				continue // the writer reports it, if the class is written
			}
			// Only a file that isn't there: one that is may be another
			// compile's, which this one doesn't write.
			if f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); err == nil {
				f.Close()
				a.files = append(a.files, path)
			}
		}
		a.took += time.Since(start)
	}
}

// mkdir creates directory dir and its parents, noting those it creates,
// and reports whether dir is there.
func (a *ahead) mkdir(dir string) bool {
	if ok, seen := a.dirSeen[dir]; seen {
		return ok
	}
	var missing []string
	for d := dir; ; {
		if _, err := os.Stat(d); err == nil {
			break
		}
		missing = append(missing, d)
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	ok := true
	for i := len(missing) - 1; i >= 0 && ok; i-- {
		err := os.Mkdir(missing[i], 0o755)
		if err == nil {
			a.dirs = append(a.dirs, missing[i])
		}
		// A writer may have made it meanwhile.
		ok = err == nil || os.IsExist(err)
	}
	a.dirSeen[dir] = ok
	return ok
}

// finish ends the creating and removes what the compile didn't use: the
// files created whose paths aren't in written, and the directories
// created that are left empty. The compile's writers must be done.
// Only the first call counts, so that a compile can defer one for its
// failures: that one, with no file written, removes them all.
func (a *ahead) finish(written []string) {
	a.once.Do(func() {
		a.stop.Store(true)
		a.drain()
		keep := make(map[string]bool, len(written))
		for _, p := range written {
			keep[p] = true
		}
		for _, p := range a.files {
			if keep[p] {
				continue
			}
			// Still empty: on a file system that folds case, the file
			// may be one the compile wrote under another spelling.
			if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() && fi.Size() == 0 && os.Remove(p) == nil {
				a.removed++
			}
		}
		for i := len(a.dirs) - 1; i >= 0; i-- {
			os.Remove(a.dirs[i]) // fails if a class was written there
		}
	})
}

// declaredClasses yields the internal names of the classes that files
// declare, nested ones too, and of the files' facades: the class files
// that the sources alone say a compile writes. An expect class has none
// of its own, and local and anonymous classes, lambdas and the like are
// named only when code is generated.
func declaredClasses(files []*syntax.File) iter.Seq[string] {
	return func(yield func(string) bool) {
		var class func(prefix string, d *syntax.ClassDecl) bool
		class = func(prefix string, d *syntax.ClassDecl) bool {
			if d.Name == "" || d.Anonymous || d.Local || d.Expect {
				return true // an expect class's nested classes are expect too
			}
			name := prefix + d.Name
			if !yield(name) {
				return false
			}
			for _, m := range d.Members {
				if n, ok := m.(*syntax.ClassDecl); ok && !class(name+"$", n) {
					return false
				}
			}
			return true
		}
		for _, f := range files {
			if f == nil {
				continue
			}
			prefix := ""
			if f.Package != "" {
				prefix = strings.ReplaceAll(f.Package, ".", "/") + "/"
			}
			for _, d := range f.Decls {
				if d, ok := d.(*syntax.ClassDecl); ok && !class(prefix, d) {
					return
				}
			}
			if f.HasFacade() {
				if !yield(f.Class()) || f.Part != "" && !yield(f.Facade) {
					return
				}
			}
		}
	}
}

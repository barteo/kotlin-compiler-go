package driver

import (
	"strings"
	"sync"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// Program is a program compiled in memory: see CompileMem.
type Program struct {
	// Classes are the class files, by internal name.
	Classes map[string][]byte
	// Resources are the other outputs, such as the module file, by path.
	Resources map[string][]byte
	// ClassPath is the class path the program was compiled against,
	// left open for running it: the caller closes it.
	ClassPath *classpath.Path
}

// CompileMem compiles the given .kt files as Compile does, keeping the
// outputs in memory, and returns them with the warnings. opts.OutDir and
// opts.Sink are ignored.
func CompileMem(paths []string, opts Options) (*Program, []*syntax.Error, error) {
	prog := &Program{Classes: map[string][]byte{}, Resources: map[string][]byte{}}
	var mu sync.Mutex
	opts.Sink = func(path string, data []byte) {
		mu.Lock()
		defer mu.Unlock()
		if name, ok := strings.CutSuffix(path, ".class"); ok {
			prog.Classes[name] = data
		} else {
			prog.Resources[path] = data
		}
	}
	opts.Libraries = nil
	opts.keepClassPath = func(cp *classpath.Path) { prog.ClassPath = cp }
	var warnings []*syntax.Error
	err := compile(paths, opts, &warnings)
	if err != nil {
		if prog.ClassPath != nil {
			prog.ClassPath.Close()
		}
		return nil, warnings, err
	}
	return prog, warnings, nil
}

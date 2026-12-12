package ic

import (
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/gob"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Version is the version of the state's format: a state of another is a
// state of none.
const Version = 2

// State is what an incremental compile of a module keeps for the next: its
// options, and what each source file compiled to.
type State struct {
	Version int
	// Key says what the module was compiled with: its options, class path
	// and compiler. A compile with another key compiles everything.
	Key string
	// Files are the module's Kotlin files, by path.
	Files map[string]*File
	// Facades are the multi-file classes' facades: their class files and
	// the files of their parts.
	Facades map[string]*Facade
	// Module is the .kotlin_module file the compile wrote, by its slash
	// path under the output directory.
	Module string
}

// File is what a source file compiled to.
type File struct {
	Hash uint64 // of its text
	// Outputs are its class files: those of its classes, but a multi-file
	// class's facade (Facade.Output).
	Outputs []Output
	// HasFacade is set if it has a facade class, Class, the facade or part
	// of a multi-file class Facade if Part is set: what the .kotlin_module
	// file lists.
	HasFacade           bool
	Class, Facade, Part string
	// Lookups are the names it looked up, as the checker reports them.
	Lookups []Key
	// Inlines are the other files whose inline functions' bodies its
	// classes copy, by path: a compile of it checks them too.
	Inlines []string
	// ABI is what its classes declare (ClassABI.Members).
	ABI map[Key]uint64
	// Classes are its named classes, which other files may extend.
	Classes []Class
	// Warnings are its warnings, which an incremental compile that
	// doesn't check it reports again.
	Warnings []Diagnostic
}

// Facade is a multi-file class's facade.
type Facade struct {
	Output Output
	Parts  []string // the files of its parts, by path
}

// Output is a class file the compile wrote.
type Output struct {
	Name string // internal name
	Size int64
	Sum  uint64 // FNV-64a of its bytes
}

// Class is a named class of a file.
type Class struct {
	Name   string   // dotted name, as Key's scope names it
	Supers []string // dotted names of its superclass and interfaces
	Sealed bool
}

// Diagnostic is a warning, as syntax.Error has it.
type Diagnostic struct {
	File      string
	Line, Col int
	Msg       string
	Code      string
}

// Sum returns the FNV-64a hash of data.
func Sum(data []byte) uint64 {
	h := fnv.New64a()
	h.Write(data)
	return h.Sum64()
}

const stateFile = "state.bin"

// marker is the file that a compile writes to the output directory before
// it changes it and removes after it saved the state: if it is there, the
// output directory may not be what the state says.
const marker = "in-progress"

// Load reads the state in dir. It returns nil, and no error, if there is
// none, or one of another version, or one a compile was interrupted after
// it began to change the output directory.
func Load(dir string) (*State, error) {
	if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
		return nil, nil
	}
	f, err := os.Open(filepath.Join(dir, stateFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var st State
	if err := gob.NewDecoder(flate.NewReader(bufio.NewReader(f))).Decode(&st); err != nil || st.Version != Version {
		return nil, nil // not a state this compiler reads
	}
	return &st, nil
}

// Save writes st to dir, atomically.
func (st *State) Save(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	st.Version = Version
	var buf bytes.Buffer
	zw, _ := flate.NewWriter(&buf, flate.BestSpeed)
	if err := gob.NewEncoder(zw).Encode(st); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, stateFile+".*")
	if err != nil {
		return err
	}
	if _, err := io.Copy(tmp, &buf); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, stateFile))
}

// Begin marks dir's output directory as being changed (see Load).
func Begin(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, marker), nil, 0o644)
}

// End removes Begin's mark, once the state is saved.
func End(dir string) error {
	err := os.Remove(filepath.Join(dir, marker))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Discard removes the state in dir, so the next compile compiles
// everything.
func Discard(dir string) error {
	err := os.Remove(filepath.Join(dir, stateFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Check reports whether the class files the state lists are in outDir as
// it wrote them: the same sizes. It returns the first that isn't.
func (st *State) Check(outDir string) error {
	check := func(o Output) error {
		fi, err := os.Stat(filepath.Join(outDir, filepath.FromSlash(o.Name)+".class"))
		if err != nil {
			return err
		}
		if fi.Size() != o.Size {
			return fmt.Errorf("%s.class changed", o.Name)
		}
		return nil
	}
	for _, f := range st.Files {
		for _, o := range f.Outputs {
			if err := check(o); err != nil {
				return err
			}
		}
	}
	for _, fc := range st.Facades {
		if err := check(fc.Output); err != nil {
			return err
		}
	}
	return nil
}

// Paths returns the state's files' paths, sorted.
func (st *State) Paths() []string {
	paths := make([]string, 0, len(st.Files))
	for p := range st.Files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	return paths
}

// libraryScope reports whether a lookup's scope is a package or class of
// the JDK or the Kotlin standard library, where a module can't declare
// anything: such lookups aren't kept.
func libraryScope(scope string) bool {
	for _, p := range []string{"kotlin", "java", "javax", "jdk", "sun"} {
		if scope == p || strings.HasPrefix(scope, p+".") {
			return true
		}
	}
	return false
}

// KeepLookups returns the lookups an incremental compile needs of those a
// file made: sorted, without duplicates and those of library scopes.
func KeepLookups(lookups []Key) []Key {
	out := slices.DeleteFunc(slices.Clone(lookups), func(k Key) bool { return libraryScope(k.Scope) })
	slices.SortFunc(out, func(a, b Key) int {
		if c := strings.Compare(a.Scope, b.Scope); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return slices.Compact(out)
}

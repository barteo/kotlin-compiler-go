package driver

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// fileClasses are the classes of a compile, by the path of the file each
// is of ("" for a multi-file class's facade), and name.
type fileClasses map[string]map[string][]byte

// compileClasses compiles srcs as opts says, checking and generating the
// files pick returns (all if pick is nil), and returns their classes.
func compileClasses(srcs []string, opts Options, pick func(files []*syntax.File, srcs []string) map[*syntax.File]bool) (fileClasses, error) {
	out := fileClasses{}
	var mu sync.Mutex
	var paths []string
	h := &hooks{only: pick, emit: func(i int, name string, data []byte) {
		mu.Lock()
		defer mu.Unlock()
		path := ""
		if i >= 0 {
			path = paths[i]
		}
		if out[path] == nil {
			out[path] = map[string][]byte{}
		}
		out[path][name] = data
	}, checked: func(files []*syntax.File, _ map[*syntax.File]bool) {
		paths = make([]string, len(files))
		for i, f := range files {
			paths[i] = f.Path
		}
	}}
	var warnings []*syntax.Error
	err := compile(srcs, opts, &warnings, h)
	return out, err
}

// TestPartial compiles each file of each corpus with the files it needs
// (inlineClosure) only, and requires its classes to be those of a whole
// compile. $KC_PARTIAL_MAX limits the files of a corpus compiled so
// (default 40), spread over it.
func TestPartial(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	limit := 40
	if s := os.Getenv("KC_PARTIAL_MAX"); s != "" {
		limit, _ = strconv.Atoi(s)
	}
	for name, srcs := range determinismCorpora(t) {
		if len(srcs) < 2 {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			opts := corpusOptions(srcs, lib)
			opts.Jobs = 4
			whole, err := compileClasses(srcs, opts, nil)
			if err != nil {
				t.Skipf("compile: %v", err)
			}
			step := max(1, len(srcs)/max(1, limit))
			for k := 0; k < len(srcs); k += step {
				target := srcs[k]
				var closure []string
				part, err := compileClasses(srcs, opts, func(files []*syntax.File, texts []string) map[*syntax.File]bool {
					for i, f := range files {
						if f.Path == target {
							set := inlineClosure(files, map[int]bool{i: true}, func(i int) map[string]bool { return identifiers(texts[i]) })
							only := map[*syntax.File]bool{}
							for j := range set {
								only[files[j]] = true
								closure = append(closure, files[j].Path)
							}
							return only
						}
					}
					t.Fatalf("%s not parsed", target)
					return nil
				})
				if err != nil {
					t.Errorf("%s: compile: %v", target, err)
					continue
				}
				slices.Sort(closure)
				for _, path := range closure {
					if d := diffClasses(whole[path], part[path]); d != "" {
						if dir := os.Getenv("KC_PARTIAL_DUMP"); dir != "" {
							for name, data := range part[path] {
								if !bytes.Equal(data, whole[path][name]) {
									base := filepath.Join(dir, strings.ReplaceAll(name, "/", "_"))
									os.WriteFile(base+".whole.class", whole[path][name], 0o644)
									os.WriteFile(base+".part.class", data, 0o644)
								}
							}
						}
						t.Errorf("compiling %s (with %d files): classes of %s: %s", target, len(closure), path, d)
					}
				}
				for name, data := range part[""] {
					if !bytes.Equal(whole[""][name], data) {
						t.Errorf("compiling %s: facade %s differs", target, name)
					}
				}
			}
		})
	}
}

// diffClasses returns how two sets of classes differ, or "".
func diffClasses(want, got map[string][]byte) string {
	var diffs []string
	for name, w := range want {
		g, ok := got[name]
		switch {
		case !ok:
			diffs = append(diffs, "missing "+name)
		case !bytes.Equal(w, g):
			diffs = append(diffs, fmt.Sprintf("differs %s (%d, %d bytes)", name, len(w), len(g)))
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			diffs = append(diffs, "extra "+name)
		}
	}
	slices.Sort(diffs)
	return strings.Join(diffs, "; ")
}

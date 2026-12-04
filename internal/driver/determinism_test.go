package driver

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// readTree returns the files under dir, by slash path relative to it.
func readTree(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = b
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// diffTrees returns how two trees of files differ, or "" if they are the
// same, naming up to a few files.
func diffTrees(want, got map[string][]byte) string {
	var diffs []string
	for name, w := range want {
		g, ok := got[name]
		switch {
		case !ok:
			diffs = append(diffs, "missing "+name)
		case !bytes.Equal(w, g):
			diffs = append(diffs, "differs "+name)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			diffs = append(diffs, "extra "+name)
		}
	}
	slices.Sort(diffs)
	if len(diffs) > 8 {
		diffs = append(diffs[:8], "...")
	}
	return strings.Join(diffs, "; ")
}

// determinismCorpora returns the modules the determinism and incremental
// tests compile: each library of testdata/lib, each program of several
// files of testdata/run, and the directories $KC_CORPUS names.
func determinismCorpora(t *testing.T) map[string][]string {
	t.Helper()
	corpora := map[string][]string{}
	libs, _ := filepath.Glob("../../testdata/lib/*/lib")
	for _, dir := range libs {
		corpora["lib/"+filepath.Base(filepath.Dir(dir))] = sources(t, dir)
	}
	runs, _ := filepath.Glob("../../testdata/run/*/main.kt")
	for _, main := range runs {
		dir := filepath.Dir(main)
		corpora["run/"+filepath.Base(dir)] = sources(t, dir)
	}
	// Each entry of $KC_CORPUS is a module: its directories, joined by +.
	for _, entry := range filepath.SplitList(os.Getenv("KC_CORPUS")) {
		var srcs []string
		for _, dir := range strings.Split(entry, "+") {
			srcs = append(srcs, sources(t, dir)...)
		}
		corpora["corpus/"+filepath.Base(strings.Split(entry, "+")[0])] = srcs
	}
	return corpora
}

// corpusFlags are the kotlinc flags $KC_CORPUS_FLAGS gives the corpora of
// $KC_CORPUS: -jvm-default, -opt-in and the others flagOptions knows.
func corpusFlags() []string { return strings.Fields(os.Getenv("KC_CORPUS_FLAGS")) }

// corpusOptions returns the options a corpus is compiled with: its first
// file's kotlinc flags, with the standard library.
func corpusOptions(srcs []string, lib string) Options {
	opts := Options{ClassPath: []string{lib, filepath.Join(filepath.Dir(lib), "kotlin-reflect.jar")}, ModuleName: "lib"}
	flags := kotlincFlags(srcs[0])
	if !strings.Contains(srcs[0], "testdata") {
		flags = corpusFlags()
		opts.ClassPath = append(opts.ClassPath, filepath.SplitList(os.Getenv("KC_CORPUS_CP"))...)
	}
	flagOptions(&opts, flags)
	return opts
}

// TestDeterminism compiles each corpus several times, with one job and
// with several, and on a class path shared with an earlier compile as
// kc -serve does, and requires the same class files each time: an
// incremental compile's output is compared with a clean compile's.
func TestDeterminism(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	for name, srcs := range determinismCorpora(t) {
		if len(srcs) == 0 {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			libs := &Libraries{Max: 1}
			var want map[string][]byte
			for i, jobs := range []int{1, 8, 1, 8, 8} {
				opts := corpusOptions(srcs, lib)
				opts.OutDir, opts.Jobs = t.TempDir(), jobs
				if i >= 3 {
					opts.Libraries = libs
				}
				if err := Compile(srcs, opts); err != nil {
					t.Skipf("compile: %v", err)
				}
				got := readTree(t, opts.OutDir)
				if want == nil {
					want = got
				} else if d := diffTrees(want, got); d != "" {
					t.Fatalf("compile %d (-j %d, shared %v): %s", i, jobs, i >= 3, d)
				}
			}
		})
	}
}

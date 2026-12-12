package driver

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// outputFiles returns the files under dir by path relative to it, with
// '/', and the directories, each ending in '/'. A dir that isn't there
// has none.
func outputFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			files[rel+"/"] = ""
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		files[rel] = string(b)
		return nil
	})
	return files
}

// TestCreatedAhead compiles programs one after another to an output
// directory that is emptied in between, as a build's task does, with the
// Libraries that remember what each wrote: the next compile creates
// those class files ahead, and must leave the directory as a compile
// without Libraries does, with no file of a class that is gone and
// nothing at all after a compile that fails.
func TestCreatedAhead(t *testing.T) {
	progs := []struct {
		src  string
		fail bool
	}{
		{"package p\nclass A { class N\n companion object { fun g() = 1 } }\nobject O\nfun f() = A.g()\n", false},
		// N, the companion and O are gone, and q.B is new.
		{"package p\nclass A\nfun f() = 2\n", false},
		{"package q\nclass B { fun h(): Int = 1 }\n", false},
		// Fails after the files of q.B were created ahead.
		{"package q\nclass B { fun h(): Int = \"s\" }\nclass C\n", true},
		{"package p\nclass A { class N }\nfun f() = 3\n", false},
	}
	dir := t.TempDir()
	compile := func(src, out string, libs *Libraries) error {
		path := filepath.Join(dir, "a.kt")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return Compile([]string{path}, Options{OutDir: out, Jobs: 2, NoJDK: true, Libraries: libs})
	}
	ls := &Libraries{}
	defer ls.Close()
	out := filepath.Join(dir, "build", "classes")
	for i, p := range progs {
		alone := filepath.Join(dir, "alone")
		for _, d := range []string{alone, filepath.Join(dir, "build")} {
			if err := os.RemoveAll(d); err != nil {
				t.Fatal(err)
			}
		}
		aloneErr := compile(p.src, alone, nil)
		err := compile(p.src, out, ls)
		if (err != nil) != p.fail || (aloneErr != nil) != p.fail {
			t.Fatalf("program %d: errors %v and, alone, %v; want failure %t", i, err, aloneErr, p.fail)
		}
		got, want := outputFiles(t, out), outputFiles(t, alone)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("program %d: the output directory has %v, want %v", i, slices.Sorted(mapKeys(got)), slices.Sorted(mapKeys(want)))
		}
		if _, err := os.Stat(filepath.Join(dir, "build")); p.fail && err == nil {
			t.Errorf("program %d: the failed compile left the directories it made", i)
		}
	}
}

func mapKeys(m map[string]string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// TestCreatedAheadKeepsFiles compiles to a directory that has files: a
// class file of a class the last compile wrote and this one doesn't,
// which is empty, as a file created ahead is, and others' files. They
// stay as they are, as without creating ahead: only a file the compile
// itself created is its to remove.
func TestCreatedAheadKeepsFiles(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.kt")
	out := filepath.Join(dir, "out")
	ls := &Libraries{}
	defer ls.Close()
	compile := func(code string) {
		t.Helper()
		if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := Compile([]string{src}, Options{OutDir: out, Jobs: 1, NoJDK: true, Libraries: ls}); err != nil {
			t.Fatal(err)
		}
	}
	compile("package p\nclass A\nclass Old\n")
	old := filepath.Join(out, "p", "Old.class")
	if err := os.WriteFile(old, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(out, "p", "notes.txt")
	if err := os.WriteFile(other, []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	compile("package p\nclass A\n")
	if fi, err := os.Stat(old); err != nil || fi.Size() != 0 {
		t.Errorf("the empty class file that was there is gone or changed: %v", err)
	}
	if b, _ := os.ReadFile(other); string(b) != "kept" {
		t.Errorf("another file in the output directory is %q, want it kept", b)
	}
	if fi, err := os.Stat(filepath.Join(out, "p", "A.class")); err != nil || fi.Size() == 0 {
		t.Errorf("p/A.class isn't written: %v", err)
	}
}

// TestAhead checks ahead itself: it creates the files of the names it is
// given, but for those that are there or would be outside the directory,
// and at the end removes those not written, with the directories it made
// for them alone.
func TestAhead(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(filepath.Join(out, "there"), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(out, "there", "E.class")
	if err := os.WriteFile(existing, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a := startAhead(out)
	a.add(slices.Values([]string{"a/A", "a/b/B", "gone/deep/G", "there/E", "there/F", "../evil", "a/A"}))
	a.add(strings.SplitSeq("a/C\nTop", "\n"))
	// As the writers would: a/A and Top are written, and a/b/B under
	// another spelling of its path, as on a file system that folds case.
	written := []string{filepath.Join(out, "a", "A.class"), filepath.Join(out, "Top.class"), filepath.Join(out, "a", "b", "b.class")}
	a.drain()
	for _, p := range []string{written[0], written[1], filepath.Join(out, "a", "b", "B.class")} {
		if err := os.WriteFile(p, []byte("class"), 0o644); err != nil {
			t.Fatalf("%s wasn't created ahead: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(out), "evil.class")); err == nil {
		t.Error("a file was created outside the output directory")
	}
	a.finish(written)
	a.finish(nil) // only the first call counts
	got := slices.Sorted(mapKeys(outputFiles(t, out)))
	want := []string{"./", "Top.class", "a/", "a/A.class", "a/b/", "a/b/B.class", "there/", "there/E.class"}
	if !slices.Equal(got, want) {
		t.Errorf("the output directory has %v, want %v", got, want)
	}
	if a.removed != 3 { // gone/deep/G, there/F and a/C
		t.Errorf("removed %d files, want 3", a.removed)
	}
}

// TestDeclaredClasses checks the class files that sources alone say a
// compile writes.
func TestDeclaredClasses(t *testing.T) {
	parse := func(path, src string) *syntax.File {
		f, errs := syntax.Parse(path, src)
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		return f
	}
	files := []*syntax.File{
		parse("a.kt", "package p.q\nclass A { class N { object M }\n companion object\n fun f() { class Local } }\ninterface I\nenum class E { X }\nfun top() = object {}\n"),
		parse("b.kt", "class B\ntypealias T = B\n"),
		parse("c.kt", "package p\nexpect class X { class Y }\nexpect fun e(): Int\nclass Z\n"),
		parse("d.kt", "@file:JvmName(\"Named\")\npackage r\nval v = 1\n"),
		nil, // a file the parser gave up on
	}
	got := slices.Collect(declaredClasses(files))
	want := []string{"p/q/A", "p/q/A$N", "p/q/A$N$M", "p/q/A$Companion", "p/q/I", "p/q/E", "p/q/AKt", "B", "BKt", "p/Z", "r/Named"}
	if !slices.Equal(got, want) {
		t.Errorf("declaredClasses = %v, want %v", got, want)
	}
}

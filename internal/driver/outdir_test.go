package driver

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestClassFilePath checks that a class's file is under the output
// directory, or else is an error: a name with an empty, "." or ".."
// segment, or a backslash, of a declaration in backticks or of a method
// in a class file on the class path, would put it elsewhere.
func TestClassFilePath(t *testing.T) {
	out := filepath.Join("build", "classes")
	for _, tc := range []struct {
		name string
		want string // relative to out, with '/'; "" for an error
	}{
		{"A", "A.class"},
		{"a/b/C", "a/b/C.class"},
		{"a/b/C$D$1", "a/b/C$D$1.class"},
		{"C$main$$inlined$f$1", "C$main$$inlined$f$1.class"},
		{"a/b/has space", "a/b/has space.class"},
		{"..", ""},
		{".", ""},
		{"", ""},
		{"/A", ""},
		{"a//A", ""},
		{"A/", ""},
		{"x/../../evil", ""},
		{"C$main$$inlined$x/../../../../evil$1", ""},
		{"a/../A", ""},
		{"../A", ""},
		{`a\b`, ""},
		{`x\..\..\evil`, ""},
	} {
		got, err := classFilePath(out, tc.name)
		if tc.want == "" {
			if err == nil {
				t.Errorf("classFilePath(%q) = %q, want an error", tc.name, got)
			}
			continue
		}
		if want := filepath.Join(out, filepath.FromSlash(tc.want)); err != nil || got != want {
			t.Errorf("classFilePath(%q) = %q, %v, want %q", tc.name, got, err, want)
		}
	}
}

// classFilesOutside returns the class files under root that aren't under
// out.
func classFilesOutside(t *testing.T, root, out string) []string {
	t.Helper()
	var stray []string
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path == out {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".class") {
			stray = append(stray, path)
		}
		return nil
	})
	return stray
}

// TestClassFilesStayInOutDir compiles declarations whose names in
// backticks once had kc write their class files outside the output
// directory: each compile fails, and writes nothing outside it.
func TestClassFilesStayInOutDir(t *testing.T) {
	for _, src := range []string{
		"class `x/../../../evil` {}",
		"class A { class `/../../../evil` }",
		"object `x/../../../evil`",
		"interface `x/../../../evil`",
		"fun f() { class `x/../../../evil` }",
		"enum class E { `x/../../../evil` { override fun toString() = \"\" } }",
		"val x = object { fun `a/../../../../evil`() = { 1 } }",
		"class `..`",
		"class `a\\b`",
		// Without the standard library kc doesn't check @JvmName, which
		// names the file's class all the same: the class writer refuses it.
		"@file:JvmName(\"..\")\nfun f() {}",
		"@file:JvmName(\"a\\\\b\")\n@file:JvmMultifileClass\nfun f() {}",
	} {
		t.Run(src, func(t *testing.T) {
			root := t.TempDir()
			out := filepath.Join(root, "a", "b", "out")
			file := filepath.Join(root, "a", "b", "Evil.kt")
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(src+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := Compile([]string{file}, Options{OutDir: out, Jobs: 1}); err == nil {
				t.Errorf("compiled, want an error")
			}
			if stray := classFilesOutside(t, root, out); len(stray) > 0 {
				t.Errorf("class files written outside %s: %q", out, stray)
			}
		})
	}
}

// TestInlineNameFromClassPath compiles a call of an inline function from a
// library whose class file names its method x/../../../../evil, which
// the JVM doesn't allow, but kc read: the class that the copy of its
// object expression makes, Caller$main$$inlined$<method>$1, had its file
// written outside the output directory. The library is compiled with a
// name of the same length, which the test then replaces in its class
// file. kc now refuses to inline the function.
func TestInlineNameFromClassPath(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	const placeholder, evil = "xQQQQQQQQQQQQQevilinl", "x/../../../../evilinl"
	root := t.TempDir()
	write := func(path, src string) string {
		t.Helper()
		path = filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	libSrc := write("lib/L.kt", `package lib

@JvmName("`+placeholder+`")
inline fun <reified T> make(): Any = object { override fun toString() = T::class.java.name }
`)
	libOut := filepath.Join(root, "lib", "out")
	if err := Compile([]string{libSrc}, Options{OutDir: libOut, Jobs: 1, ClassPath: []string{lib}, ModuleName: "lib"}); err != nil {
		t.Fatalf("compile lib: %v", err)
	}
	class := filepath.Join(libOut, "lib", "LKt.class")
	b, err := os.ReadFile(class)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(placeholder)) {
		t.Fatalf("%s doesn't have %s", class, placeholder)
	}
	if err := os.WriteFile(class, bytes.ReplaceAll(b, []byte(placeholder), []byte(evil)), 0o644); err != nil {
		t.Fatal(err)
	}

	src := write("use/x/y/C.kt", "fun main() { println(lib.make<String>()) }\n")
	out := filepath.Join(root, "use", "x", "y", "out")
	err = Compile([]string{src}, Options{OutDir: out, Jobs: 1, ClassPath: []string{libOut, lib}})
	if err == nil || !strings.Contains(err.Error(), "isn't a valid JVM method name") {
		t.Errorf("got error %v, want one that the method's name isn't valid", err)
	}
	var stray []string
	for _, f := range classFilesOutside(t, root, out) {
		if !strings.HasPrefix(f, libOut+string(filepath.Separator)) {
			stray = append(stray, f)
		}
	}
	if len(stray) > 0 {
		t.Errorf("class files written outside %s: %q", out, stray)
	}
}

// TestSyncOutput compiles into a directory again with SyncOutput: the
// files whose bytes don't change are kept as they were, changed ones
// are written, the class and module files of an earlier compile that
// this one doesn't write are deleted, with the directories that leaves
// empty, and other files are kept. The directory ends up as a compile
// into an empty one leaves it.
func TestSyncOutput(t *testing.T) {
	root := t.TempDir()
	write := func(rel, text string) string {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	a := write("src/A.kt", "package p\n\nclass A { fun f() = { 1 } }\n")
	b := write("src/B.kt", "package p.q\n\nfun b() = 1\n")
	srcs := []string{a, b}
	out := filepath.Join(root, "out")
	compile := func(dir string, sync bool) {
		t.Helper()
		if err := Compile(srcs, Options{OutDir: dir, Jobs: 1, SyncOutput: sync, ModuleName: "m"}); err != nil {
			t.Fatal(err)
		}
	}
	compile(out, true)

	// What another compile left: a class in a package this one has,
	// one in a package of its own, a module file, and a file that isn't
	// a compile's.
	write("out/p/Gone.class", "stale")
	write("out/old/deeper/Gone.class", "stale")
	write("out/META-INF/old.kotlin_module", "stale")
	notes := write("out/notes.txt", "kept")
	// Files that are kept stay as they were: their times say so.
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	before := map[string]os.FileInfo{}
	filepath.WalkDir(out, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			os.Chtimes(path, old, old)
			before[path], _ = os.Stat(path)
		}
		return err
	})

	write("src/B.kt", "package p.q\n\nfun b() = 2\n")
	compile(out, true)
	bClass := filepath.Join(out, "p", "q", "BKt.class")
	for path, fi := range before {
		now, err := os.Stat(path)
		switch {
		case strings.HasSuffix(path, "Gone.class") || strings.HasSuffix(path, "old.kotlin_module"):
			if err == nil {
				t.Errorf("%s of an earlier compile was kept", path)
			}
		case path == bClass:
			if err != nil || now.ModTime().Equal(old) {
				t.Errorf("%s, changed, wasn't written: %v", path, err)
			}
		case err != nil:
			t.Errorf("%s: %v", path, err)
		case !now.ModTime().Equal(old) || !os.SameFile(fi, now):
			t.Errorf("%s, unchanged, was written again", path)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "old")); err == nil {
		t.Errorf("the directory the stale class left empty was kept")
	}
	if _, err := os.Stat(notes); err != nil {
		t.Errorf("a file that isn't a compile's was deleted: %v", err)
	}

	// The same as a compile into an empty directory, but for notes.txt.
	fresh := filepath.Join(root, "fresh")
	compile(fresh, false)
	os.Remove(notes)
	if got, want := tree(t, out), tree(t, fresh); got != want {
		t.Errorf("synced output:\n%s\nwant, as compiled into an empty directory:\n%s", got, want)
	}

	// Without SyncOutput, nothing is deleted.
	stale := write("fresh/p/Gone.class", "stale")
	srcs = []string{a}
	compile(fresh, false)
	if _, err := os.Stat(stale); err != nil {
		t.Errorf("without SyncOutput, a file was deleted: %v", err)
	}
}

// TestSyncOutputHere syncs the current directory, -d ., kc's default:
// what an earlier compile left is deleted there too.
func TestSyncOutputHere(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "A.kt")
	if err := os.WriteFile(src, []byte("package p\n\nclass A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "out")
	stale := filepath.Join(out, "old", "deeper", "Gone.class")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(out)
	if err := Compile([]string{src}, Options{OutDir: ".", Jobs: 1, SyncOutput: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "old")); err == nil {
		t.Errorf("the directory the stale class left empty was kept")
	}
	if _, err := os.Stat(filepath.Join(out, "p", "A.class")); err != nil {
		t.Errorf("A.class: %v", err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Errorf("the output directory: %v", err)
	}
}

// TestSyncOutputLink checks that SyncOutput doesn't write through a link
// where a class file goes: the link is replaced, and the file it points
// to is left as it was.
func TestSyncOutputLink(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "A.kt")
	if err := os.WriteFile(src, []byte("class A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "target")
	if err := os.WriteFile(target, []byte("target"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(out, "A.class")); err != nil {
		t.Skipf("no symbolic links: %v", err)
	}
	if err := Compile([]string{src}, Options{OutDir: out, Jobs: 1, SyncOutput: true}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(target); string(b) != "target" {
		t.Errorf("the link's target was written: %q", b)
	}
	if fi, err := os.Lstat(filepath.Join(out, "A.class")); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("A.class isn't a file: %v", err)
	}
}

// TestShadowDir compiles with a shadow directory: the output directory's
// files are hard links to the shadow directory's, refilled as links
// after a build deletes the output directory, a changed class is a new
// file rather than one written over, so that other links to the old
// one keep its bytes, and stale files go from both directories.
func TestShadowDir(t *testing.T) {
	root := t.TempDir()
	write := func(rel, text string) string {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	srcs := []string{
		write("src/A.kt", "package p\n\nclass A { fun f() = { 1 } }\n"),
		write("src/B.kt", "package p.q\n\nfun b() = 1\n"),
	}
	out, shadow := filepath.Join(root, "out"), filepath.Join(root, "shadow")
	compile := func() {
		t.Helper()
		if err := Compile(srcs, Options{OutDir: out, ShadowDir: shadow, Jobs: 1, ModuleName: "m"}); err != nil {
			t.Fatal(err)
		}
	}
	// linked checks that each file under out is a link to its copy in
	// shadow, and returns the copies' infos by their path under out.
	linked := func() map[string]os.FileInfo {
		t.Helper()
		infos := map[string]os.FileInfo{}
		filepath.WalkDir(out, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(out, path)
			fi, err1 := os.Stat(path)
			si, err2 := os.Stat(filepath.Join(shadow, rel))
			if err1 != nil || err2 != nil || !os.SameFile(fi, si) {
				t.Errorf("%s isn't a link to its shadow copy: %v %v", rel, err1, err2)
			}
			infos[rel] = si
			return nil
		})
		return infos
	}
	compile()
	first := linked()
	if len(first) == 0 {
		t.Fatal("no files written")
	}

	// A build deletes the output directory: it is refilled with links to
	// the same files.
	if err := os.RemoveAll(out); err != nil {
		t.Fatal(err)
	}
	compile()
	for rel, fi := range linked() {
		if !os.SameFile(fi, first[rel]) {
			t.Errorf("%s, unchanged, was written again", rel)
		}
	}

	// A changed class: another link to the old file keeps the old bytes.
	bRel := filepath.Join("p", "q", "BKt.class")
	oldB, _ := os.ReadFile(filepath.Join(out, bRel))
	keep := filepath.Join(root, "keep.class")
	if err := os.Link(filepath.Join(out, bRel), keep); err != nil {
		t.Fatal(err)
	}
	write("out/p/Gone.class", "stale")
	write("shadow/old/Gone.class", "stale")
	write("src/B.kt", "package p.q\n\nfun b() = 2\n")
	compile()
	now := linked()
	if os.SameFile(now[bRel], first[bRel]) {
		t.Errorf("%s, changed, is the old file", bRel)
	}
	if b, _ := os.ReadFile(keep); string(b) != string(oldB) {
		t.Errorf("another link to the old %s was written over", bRel)
	}
	for _, p := range []string{"out/p/Gone.class", "shadow/old"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err == nil {
			t.Errorf("%s of an earlier compile was kept", p)
		}
	}
	fresh := filepath.Join(root, "fresh")
	if err := Compile(srcs, Options{OutDir: fresh, Jobs: 1, ModuleName: "m"}); err != nil {
		t.Fatal(err)
	}
	want := tree(t, fresh)
	if got := tree(t, out); got != want {
		t.Errorf("output:\n%s\nwant, as compiled into an empty directory:\n%s", got, want)
	}
	if got := tree(t, shadow); got != want {
		t.Errorf("shadow directory:\n%s\nwant:\n%s", got, want)
	}

	// The shadow directory may not be in the output directory, nor the
	// other way around.
	for _, sh := range []string{out, filepath.Join(out, "shadow"), root} {
		if err := Compile(srcs, Options{OutDir: out, ShadowDir: sh, Jobs: 1}); err == nil {
			t.Errorf("shadow directory %s for output directory %s: no error", sh, out)
		}
	}
}

// TestShadowDirOtherDevice checks that the output directory is written,
// not linked, when the shadow directory is on another file system.
func TestShadowDirOtherDevice(t *testing.T) {
	root := t.TempDir()
	other, err := os.MkdirTemp("/dev/shm", "kc-shadow-")
	if err != nil {
		t.Skipf("no /dev/shm: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(other) })
	src := filepath.Join(root, "A.kt")
	if err := os.WriteFile(src, []byte("package p\n\nclass A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "out")
	if err := os.Mkdir(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if os.Link(src, filepath.Join(other, "probe")) == nil {
		t.Skip("/dev/shm is on the same file system")
	}
	for range 2 {
		if err := Compile([]string{src}, Options{OutDir: out, ShadowDir: other, Jobs: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := tree(t, out), tree(t, other); !strings.Contains(want, got) || got == "" {
		t.Errorf("output:\n%s\nshadow directory:\n%s", got, want)
	}
}

// tree lists the files under dir, with their bytes' lengths and a
// checksum, one per line.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var lines []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		lines = append(lines, fmt.Sprintf("%s %d %x", filepath.ToSlash(rel), len(b), sha256.Sum256(b)))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

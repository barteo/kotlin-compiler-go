package driver

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

package driver

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestCompileJar checks that -d app.jar writes a jar of a directory
// build's files, with a manifest naming the first file's main.
func TestCompileJar(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "zmain.kt")
	b := filepath.Join(dir, "lib.kt")
	os.WriteFile(a, []byte("package demo\n\nfun main() { println(greet(\"jar\")) }\n"), 0o644)
	os.WriteFile(b, []byte("package demo\n\nclass Box(val v: Int)\n\nfun greet(s: String) = \"hello, \" + s\n\nobject Other { @JvmStatic fun main(args: Array<String>) {} }\n"), 0o644)
	for _, runtime := range []bool{false, true} {
		out := filepath.Join(dir, "out")
		os.RemoveAll(out)
		opts := Options{OutDir: out, Jobs: 2, Runtime: runtime, NoJDK: !runtime}
		if err := Compile([]string{a, b}, opts); err != nil {
			t.Fatal(err)
		}
		jar := filepath.Join(dir, "app.jar")
		opts.OutDir = jar
		if err := Compile([]string{a, b}, opts); err != nil {
			t.Fatal(err)
		}
		zr, err := zip.OpenReader(jar)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		got := map[string][]byte{}
		for _, f := range zr.File {
			names = append(names, f.Name)
			r, _ := f.Open()
			got[f.Name], _ = io.ReadAll(r)
			r.Close()
		}
		zr.Close()
		if len(names) < 2 || names[0] != "META-INF/" || names[1] != "META-INF/MANIFEST.MF" {
			t.Fatalf("runtime=%v: jar starts %q", runtime, names)
		}
		m := string(got["META-INF/MANIFEST.MF"])
		if !strings.Contains(m, "Main-Class: demo.ZmainKt\r\n") || !strings.HasPrefix(m, "Manifest-Version: 1.0\r\n") {
			t.Errorf("runtime=%v: manifest %q", runtime, m)
		}
		var want []string
		filepath.WalkDir(out, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(out, path)
			rel = filepath.ToSlash(rel)
			want = append(want, rel)
			data, _ := os.ReadFile(path)
			if !bytes.Equal(got[rel], data) {
				t.Errorf("runtime=%v: %s differs in the jar", runtime, rel)
			}
			return nil
		})
		slices.Sort(want)
		if !slices.Equal(names[2:], want) {
			t.Errorf("runtime=%v: jar has %q, directory %q", runtime, names[2:], want)
		}
		if !slices.Contains(want, "META-INF/main.kotlin_module") {
			t.Errorf("runtime=%v: no module file in %q", runtime, want)
		}
	}
}

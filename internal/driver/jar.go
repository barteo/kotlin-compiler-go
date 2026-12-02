package driver

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// IsJar reports whether an output path names a jar, as kotlinc's -d
// takes one: it ends in .jar.
func IsJar(path string) bool {
	return strings.HasSuffix(strings.ToLower(path), ".jar")
}

// compileJar compiles into the jar opts.OutDir names: its manifest,
// with the program's main class, then the class files and the module
// file, in name order.
func compileJar(paths []string, opts Options, warnings *[]*syntax.Error) error {
	out := opts.OutDir
	files := map[string][]byte{}
	var mu sync.Mutex
	opts.Sink = func(path string, data []byte) {
		mu.Lock()
		files[path] = data
		mu.Unlock()
	}
	if err := compile(paths, opts, warnings); err != nil {
		return err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	manifest := "Manifest-Version: 1.0\r\nCreated-By: kc\r\n"
	if main := jarMain(paths, files); main != "" {
		manifest += "Main-Class: " + strings.ReplaceAll(main, "/", ".") + "\r\n"
	}
	manifest += "\r\n"
	for _, e := range []struct{ name, data string }{{"META-INF/", ""}, {"META-INF/MANIFEST.MF", manifest}} {
		w, err := zw.CreateHeader(jarHeader(e.name))
		if err != nil {
			return err
		}
		w.Write([]byte(e.data))
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		w, err := zw.CreateHeader(jarHeader(n))
		if err != nil {
			return err
		}
		if _, err := w.Write(files[n]); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return os.WriteFile(out, buf.Bytes(), 0o644)
}

// jarHeader is a jar entry's header, with a fixed time, so that a
// build's jar is the same each time.
func jarHeader(name string) *zip.FileHeader {
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(1980, 2, 1, 0, 0, 0, 0, time.UTC)}
	if strings.HasSuffix(name, "/") {
		h.Method = zip.Store
	}
	return h
}

// jarMain is the class of the program's main: the first source file's
// facade, if it has one, as kc run picks it, else the first class in
// name order with one.
func jarMain(paths []string, files map[string][]byte) string {
	var mains []string
	for path, data := range files {
		name, ok := strings.CutSuffix(path, ".class")
		if !ok {
			continue
		}
		info, err := cf.Parse(data)
		if err != nil {
			continue
		}
		for _, m := range info.Methods {
			if m.Name == "main" && m.Desc == "([Ljava/lang/String;)V" && m.Access&cf.AccStatic != 0 && m.Access&cf.AccPublic != 0 {
				mains = append(mains, name)
				break
			}
		}
	}
	slices.Sort(mains)
	for _, p := range paths {
		if !strings.HasSuffix(p, ".kt") {
			continue
		}
		if src, err := os.ReadFile(p); err == nil {
			if f, errs := syntax.Parse(p, string(src)); len(errs) == 0 && slices.Contains(mains, f.Facade) {
				return f.Facade
			}
		}
		break
	}
	if len(mains) > 0 {
		return mains[0]
	}
	return ""
}

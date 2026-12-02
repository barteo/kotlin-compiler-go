package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// The tests here compile testdata/bridgethrows: app/app.kt overrides the
// functions and properties of lib/lib.kt, and the bridges of the
// overrides declare the checked exceptions of a @Throws (their Exceptions
// attribute) as kotlinc's do, as do accessors of their own @Throws,
// @get:Throws or @set:Throws. They compile lib.kt with app.kt ("source"),
// and before it to a class directory that app.kt's class path has
// ("library"), whose functions keep only their Exceptions of @Throws.
// kotlinc 2.4 saw no @Throws on the functions of compiled classes, and so
// wrote none from them on the bridges in the library mode; kotlinc 2.5
// takes their Exceptions as one (KT-89698), as kc does. The modes then
// differ only in the bridges of Emp and EI: @Throws() leaves no
// Exceptions, and so the override's count. kotlinc-source.txt and
// kotlinc-library.txt are kotlinc 2.5.0-RC2's.

const bridgeThrowsDir = "../../testdata/bridgethrows"

// TestBridgeThrows compiles app.kt in both modes: its bridges must be
// kotlinc's.
func TestBridgeThrows(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	for _, mode := range []string{"source", "library"} {
		t.Run(mode, func(t *testing.T) {
			compareBridges(t, bridgeGolden(t, mode), bridgeThrows(t, kcCompiler(lib), mode))
		})
	}
}

// bridgeGolden returns kotlinc's bridges in mode, kotlinc-mode.txt.
func bridgeGolden(t *testing.T, mode string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(bridgeThrowsDir, "kotlinc-"+mode+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// TestBridgeThrowsLive compiles app.kt with kc and with a kotlinc 2.5,
// the one KC_KOTLINC_25 names or else the one on PATH, in both modes,
// and with kc against the classes of lib.kt that kotlinc compiles: the
// bridges must be the same, and the golden files'.
func TestBridgeThrowsLive(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	bin := os.Getenv("KC_KOTLINC_25")
	if bin == "" {
		var err error
		if bin, err = exec.LookPath("kotlinc"); err != nil {
			t.Skip("KC_KOTLINC_25 isn't set and kotlinc isn't on PATH")
		}
	}
	env := append(os.Environ(), "JAVA_TOOL_OPTIONS=", "_JAVA_OPTIONS=")
	cmd := exec.Command(bin, "-version")
	cmd.Env = env
	if v, _ := cmd.CombinedOutput(); !strings.Contains(string(v), "kotlinc-jvm 2.5.") {
		t.Skipf("%s isn't kotlinc 2.5: %s", bin, v)
	}
	kotlinc := func(t *testing.T, out string, cp []string, srcs ...string) {
		t.Helper()
		args := []string{"-nowarn", "-d", out}
		if len(cp) > 0 {
			args = append(args, "-cp", strings.Join(cp, string(os.PathListSeparator)))
		}
		cmd := exec.Command(bin, append(args, srcs...)...)
		cmd.Env = env
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", bin, err, b)
		}
	}
	for _, mode := range []string{"source", "library"} {
		t.Run(mode, func(t *testing.T) {
			want := bridgeThrows(t, kotlinc, mode)
			equalBridges(t, bridgeGolden(t, mode), want)
			compareBridges(t, want, bridgeThrows(t, kcCompiler(lib), mode))
		})
	}
	t.Run("kotlinc-library", func(t *testing.T) {
		// lib.kt as kotlinc writes it, app.kt with kc.
		classes := t.TempDir()
		kotlinc(t, classes, nil, filepath.Join(bridgeThrowsDir, "lib", "lib.kt"))
		out := t.TempDir()
		kcCompiler(lib)(t, out, []string{classes}, filepath.Join(bridgeThrowsDir, "app", "app.kt"))
		compareBridges(t, bridgeGolden(t, "library"), dumpBridges(t, out))
	})
}

// compiler compiles srcs to directory out, with class path cp.
type compiler func(t *testing.T, out string, cp []string, srcs ...string)

// kcCompiler returns a compile with kc, with the standard library lib.
func kcCompiler(lib string) compiler {
	return func(t *testing.T, out string, cp []string, srcs ...string) {
		t.Helper()
		opts := Options{OutDir: out, Jobs: runtime.NumCPU(), ClassPath: append([]string{lib}, cp...)}
		if err := Compile(srcs, opts); err != nil {
			t.Fatalf("compile: %v", err)
		}
	}
}

// bridgeThrows compiles testdata/bridgethrows with compile in mode and
// returns the bridges of app.kt's classes, as dumpBridges prints them.
func bridgeThrows(t *testing.T, compile compiler, mode string) []string {
	t.Helper()
	libSrc, appSrc := filepath.Join(bridgeThrowsDir, "lib", "lib.kt"), filepath.Join(bridgeThrowsDir, "app", "app.kt")
	out := t.TempDir()
	if mode == "source" {
		compile(t, out, nil, libSrc, appSrc)
	} else {
		classes := t.TempDir()
		compile(t, classes, nil, libSrc)
		compile(t, out, []string{classes}, appSrc)
	}
	return dumpBridges(t, out)
}

// dumpBridges returns the methods of the classes of dir's root package,
// app.kt's, that are bridges or declare exceptions, a line each, sorted:
// the class, "bridge" or "method", the method's name and descriptor and
// its Exceptions.
func dumpBridges(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	files, err := filepath.Glob(filepath.Join(dir, "*.class"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := cf.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range info.Methods {
			kind := "method"
			if m.Access&cf.AccBridge != 0 {
				kind = "bridge"
			} else if len(m.Throws) == 0 {
				continue
			}
			l := info.Name + " " + kind + " " + m.Name + m.Desc
			if len(m.Throws) > 0 {
				l += " throws " + strings.Join(m.Throws, ",")
			}
			out = append(out, l)
		}
	}
	slices.Sort(out)
	return out
}

// compareBridges compares kc's methods, got, with kotlinc's, want: the
// Exceptions of the bridges both write, and of every other method. kc
// doesn't write every bridge kotlinc does (Coll's lastIndexOf(String), the
// type-specialized one of an inherited member), but writes no other.
func compareBridges(t *testing.T, want, got []string) {
	t.Helper()
	split := func(ls []string) map[string]string {
		m := map[string]string{}
		for _, l := range ls {
			method, throws, _ := strings.Cut(l, " throws ")
			m[method] = throws
		}
		return m
	}
	w, g := split(want), split(got)
	compared := 0
	for _, l := range got {
		method, _, _ := strings.Cut(l, " throws ")
		wt, ok := w[method]
		if !ok {
			t.Errorf("%s: kotlinc writes no such bridge, or no Exceptions", method)
			continue
		}
		compared++
		if g[method] != wt {
			t.Errorf("%s: throws %q, want kotlinc's %q", method, g[method], wt)
		}
	}
	for method, wt := range w {
		if _, ok := g[method]; !ok && strings.Contains(method, " method ") {
			t.Errorf("%s: no Exceptions, want kotlinc's %q", method, wt)
		}
	}
	if compared < len(want)-1 {
		t.Errorf("compared %d of kotlinc's %d methods", compared, len(want))
	}
}

// equalBridges reports a difference between kotlinc's bridges, got, and a
// golden file's, want.
func equalBridges(t *testing.T, want, got []string) {
	t.Helper()
	if !slices.Equal(want, got) {
		t.Errorf("kotlinc's bridges:\n%s\nwant the golden file's:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

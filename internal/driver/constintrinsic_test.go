package driver

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// The tests here compile testdata/constintrinsic/consts.kt, const vals and
// annotation arguments that call the standard library's functions Kotlin
// 2.5 evaluates at compile time with IntrinsicConstEvaluation, and
// compare their values, as the class file stores them, with kotlinc's:
// kotlinc 2.5's with IntrinsicConstEvaluation and
// NormalizeNaNValuesInConstContext, kotlinc25.txt, and kotlinc 2.4's
// without, kotlinc24.txt, which also lists the lines of its errors.

const constsDir = "../../testdata/constintrinsic"

// constsGates are the Options with the Kotlin 2.5 language features on.
func constsGates(o Options) Options {
	o.IntrinsicConstEvaluation, o.NormalizeNaNValuesInConstContext = true, true
	return o
}

// TestIntrinsicConst compiles consts.kt with the language features on:
// every value must be kotlinc 2.5's, a NaN's bits too.
func TestIntrinsicConst(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	out := t.TempDir()
	opts := constsGates(Options{OutDir: out, Jobs: runtime.NumCPU(), ClassPath: []string{lib}})
	if err := Compile([]string{filepath.Join(constsDir, "consts.kt")}, opts); err != nil {
		t.Fatal(err)
	}
	compareConsts(t, readGolden(t, "kotlinc25.txt"), dumpConsts(t, out))
}

// TestIntrinsicConstGatesOff compiles consts.kt as Kotlin 2.4 does: the
// calls 2.4 doesn't evaluate are errors on kotlinc 2.4's lines, and the
// declarations it accepts have its values.
func TestIntrinsicConstGatesOff(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	src := filepath.Join(constsDir, "consts.kt")
	want := readGolden(t, "kotlinc24.txt")
	err := Compile([]string{src}, Options{OutDir: t.TempDir(), Jobs: runtime.NumCPU(), ClassPath: []string{lib}})
	if err == nil {
		t.Fatal("compiled, want kotlinc 2.4's errors")
	}
	var lines []int
	for _, l := range strings.Split(err.Error(), "\n") {
		// path:line:col: message
		if parts := strings.SplitN(l, ":", 4); len(parts) == 4 {
			if n, err := strconv.Atoi(parts[1]); err == nil && !slices.Contains(lines, n) {
				lines = append(lines, n)
			}
		}
	}
	slices.Sort(lines)
	if got := fmt.Sprint(lines); got != want.errors {
		t.Errorf("error lines\ngot  %s\nwant %s", got, want.errors)
	}
	// Without the declarations that are errors: kotlinc 2.4's values.
	accepted := filepath.Join(t.TempDir(), "consts.kt")
	if err := os.WriteFile(accepted, []byte(withoutLines(t, src, lines)), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := Compile([]string{accepted}, Options{OutDir: out, Jobs: runtime.NumCPU(), ClassPath: []string{lib}}); err != nil {
		t.Fatal(err)
	}
	compareConsts(t, want, dumpConsts(t, out))
}

// TestIntrinsicConstErrors compiles errors.kt with the language features
// on: its errors are kotlinc 2.5's.
func TestIntrinsicConstErrors(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	src := filepath.Join(constsDir, "errors.kt")
	opts := constsGates(Options{OutDir: t.TempDir(), Jobs: runtime.NumCPU(), ClassPath: []string{lib}})
	checkErrors(t, []string{src}, Compile([]string{src}, opts))
}

// TestIntrinsicConstLive compiles consts.kt with kc and with the kotlinc
// 2.5 that KC_KOTLINC_25 names, with the language features on, and with
// the kotlinc 2.4 on PATH without them, and compares their values.
func TestIntrinsicConstLive(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	src := filepath.Join(constsDir, "consts.kt")
	kotlinc := func(t *testing.T, bin, src string, args ...string) string {
		out := t.TempDir()
		cmd := exec.Command(bin, append(append([]string{"-nowarn", "-d", out}, args...), src)...)
		cmd.Env = append(os.Environ(), "JAVA_TOOL_OPTIONS=", "_JAVA_OPTIONS=")
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", bin, err, b)
		}
		return out
	}
	t.Run("2.5", func(t *testing.T) {
		bin := os.Getenv("KC_KOTLINC_25")
		if bin == "" {
			t.Skip("KC_KOTLINC_25 isn't set to a kotlinc 2.5")
		}
		t.Parallel()
		ref := kotlinc(t, bin, src, "-XXLanguage:+IntrinsicConstEvaluation", "-XXLanguage:+NormalizeNaNValuesInConstContext")
		out := t.TempDir()
		opts := constsGates(Options{OutDir: out, Jobs: runtime.NumCPU(), ClassPath: []string{lib}})
		if err := Compile([]string{src}, opts); err != nil {
			t.Fatal(err)
		}
		compareConsts(t, constsGolden{values: dumpConsts(t, ref)}, dumpConsts(t, out))
	})
	t.Run("2.4", func(t *testing.T) {
		bin, err := exec.LookPath("kotlinc")
		if err != nil {
			t.Skip("kotlinc not found on PATH")
		}
		cmd := exec.Command(bin, "-version")
		cmd.Env = append(os.Environ(), "JAVA_TOOL_OPTIONS=", "_JAVA_OPTIONS=")
		if v, _ := cmd.CombinedOutput(); !strings.Contains(string(v), "kotlinc-jvm 2.4.") {
			t.Skipf("kotlinc on PATH isn't 2.4: %s", v)
		}
		t.Parallel()
		want := readGolden(t, "kotlinc24.txt")
		var lines []int
		for _, f := range strings.Fields(strings.Trim(want.errors, "[]")) {
			n, _ := strconv.Atoi(f)
			lines = append(lines, n)
		}
		accepted := filepath.Join(t.TempDir(), "consts.kt")
		if err := os.WriteFile(accepted, []byte(withoutLines(t, src, lines)), 0o644); err != nil {
			t.Fatal(err)
		}
		ref := kotlinc(t, bin, accepted)
		out := t.TempDir()
		if err := Compile([]string{accepted}, Options{OutDir: out, Jobs: runtime.NumCPU(), ClassPath: []string{lib}}); err != nil {
			t.Fatal(err)
		}
		compareConsts(t, constsGolden{values: dumpConsts(t, ref)}, dumpConsts(t, out))
	})
}

// constsGolden is a golden file: the lines of kotlinc's errors, as
// fmt.Sprint prints a []int, and its values, as dumpConsts prints them.
type constsGolden struct {
	errors string
	values []string
}

func readGolden(t *testing.T, name string) constsGolden {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(constsDir, name))
	if err != nil {
		t.Fatal(err)
	}
	var g constsGolden
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if e, ok := strings.CutPrefix(l, "errors "); ok {
			g.errors = e
			continue
		}
		g.values = append(g.values, l)
	}
	return g
}

func compareConsts(t *testing.T, want constsGolden, got []string) {
	t.Helper()
	if len(got) != len(want.values) {
		t.Errorf("%d values, want %d", len(got), len(want.values))
	}
	for i := range min(len(got), len(want.values)) {
		if got[i] != want.values[i] {
			t.Errorf("got  %s\nwant %s", got[i], want.values[i])
		}
	}
}

// withoutLines returns Kotlin source file src without its declarations
// that have any of lines: a declaration starts on a line that doesn't
// start with a space or the end of a string.
func withoutLines(t *testing.T, src string, lines []int) string {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	var out, decl []string
	bad := false
	flush := func() {
		if !bad {
			out = append(out, decl...)
		}
		decl, bad = nil, false
	}
	for i, l := range strings.Split(string(b), "\n") {
		if l != "" && l[0] != ' ' && l[0] != '|' && l[0] != '#' && !strings.HasPrefix(l, `"""`) {
			flush()
		}
		decl = append(decl, l)
		bad = bad || slices.Contains(lines, i+1)
	}
	flush()
	return strings.Join(out, "\n")
}

// dumpConsts returns the ConstantValues of the fields of the classes in
// package v of dir, and the arguments of their methods' annotations, a
// line each: Floats and Doubles as their bits.
func dumpConsts(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "v", "*.class"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no classes in %s: %v", dir, err)
	}
	slices.Sort(files)
	value := func(v any) string {
		switch v := v.(type) {
		case float32:
			return fmt.Sprintf("F%08x", math.Float32bits(v))
		case float64:
			return fmt.Sprintf("D%016x", math.Float64bits(v))
		case string:
			return strconv.Quote(v)
		}
		return fmt.Sprint(v)
	}
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		info, err := cf.Parse(b)
		if err != nil {
			t.Fatal(err)
		}
		for _, fd := range info.Fields {
			if fd.Constant != nil {
				out = append(out, fmt.Sprintf("field %s %s %s", fd.Name, fd.Desc, value(fd.Constant)))
			}
		}
		for _, m := range info.Methods {
			as, err := cf.ReadMethodAnnotations(b, m.Name, m.Desc)
			if err != nil || as == nil {
				continue
			}
			for _, a := range append(as.Visible, as.Invisible...) {
				for _, p := range a.Values {
					out = append(out, fmt.Sprintf("annotation %s %s %s %c%s", m.Name, a.Type, p.Name, p.Value.Tag, value(p.Value.Const)))
				}
			}
		}
	}
	return out
}

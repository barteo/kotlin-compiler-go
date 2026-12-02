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
// 2.5 evaluates at compile time (IntrinsicConstEvaluation), and compare
// their values, as the class file stores them, a NaN's bits too
// (NormalizeNaNValuesInConstContext), with kotlinc's, kotlinc.txt.

const constsDir = "../../testdata/constintrinsic"

// TestIntrinsicConst compiles consts.kt: every value must be kotlinc's.
func TestIntrinsicConst(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	out := t.TempDir()
	opts := Options{OutDir: out, Jobs: runtime.NumCPU(), ClassPath: []string{lib}}
	if err := Compile([]string{filepath.Join(constsDir, "consts.kt")}, opts); err != nil {
		t.Fatal(err)
	}
	compareConsts(t, readGolden(t, "kotlinc.txt"), dumpConsts(t, out))
}

// TestIntrinsicConstErrors compiles errors.kt: its errors are kotlinc's.
func TestIntrinsicConstErrors(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	src := filepath.Join(constsDir, "errors.kt")
	opts := Options{OutDir: t.TempDir(), Jobs: runtime.NumCPU(), ClassPath: []string{lib}}
	checkErrors(t, []string{src}, Compile([]string{src}, opts))
}

// TestIntrinsicConstLive compiles consts.kt with kc and with a kotlinc
// 2.5, the one KC_KOTLINC_25 names or else the one on PATH, and compares
// their values.
func TestIntrinsicConstLive(t *testing.T) {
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
	src := filepath.Join(constsDir, "consts.kt")
	ref := t.TempDir()
	cmd = exec.Command(bin, "-nowarn", "-d", ref, src)
	cmd.Env = env
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", bin, err, b)
	}
	out := t.TempDir()
	if err := Compile([]string{src}, Options{OutDir: out, Jobs: runtime.NumCPU(), ClassPath: []string{lib}}); err != nil {
		t.Fatal(err)
	}
	compareConsts(t, constsGolden{values: dumpConsts(t, ref)}, dumpConsts(t, out))
}

// constsGolden is a golden file: kotlinc's values, as dumpConsts prints
// them.
type constsGolden struct {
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

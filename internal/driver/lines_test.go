package driver

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

const linesDir = "../../testdata/lines"

// TestLineTables compiles testdata/lines/lines.kt with kc and with
// kotlinc and compares the line tables of their methods, as sequences of
// lines (the instructions differ elsewhere, as kc's in-place println):
// the line marked again after an inlined call, at a catch clause, at the
// end of a try expression and of an expression body, in suspend lambdas
// and in state machines, whose @DebugMetadata's lines of suspension
// points (l) and next lines (nl) come from them and are compared too.
// The classes of copies of inline functions ($$inlined$) are left out:
// their lines are the caller's file's, where kotlinc's are the function's
// (see docs/unsupported.md, Inlining). kc's program must run under
// verification and print lines.out.
func TestLineTables(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	src := filepath.Join(linesDir, "lines.kt")
	kc := t.TempDir()
	kcCompiler(lib)(t, kc, nil, src)
	runLines(t, kc, lib)
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	ref := t.TempDir()
	if out, err := compileKotlinc(t, kotlinc, nil, "-nowarn", "-cp", lib, "-d", ref, src); err != nil {
		t.Fatalf("kotlinc: %v\n%s", err, out)
	}
	want, got := lineTables(t, ref), lineTables(t, kc)
	if len(want) == 0 {
		t.Fatal("no methods in kotlinc's classes")
	}
	for _, m := range slices.Sorted(maps.Keys(want)) {
		g, ok := got[m]
		if !ok {
			t.Errorf("%s: missing", m)
			continue
		}
		if g != want[m] {
			t.Errorf("%s: lines differ from kotlinc's\n%s", m, diff(want[m], g))
		}
	}
	for _, m := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[m]; !ok {
			t.Errorf("%s: kotlinc has no such method", m)
		}
	}
}

func runLines(t *testing.T, out, lib string) {
	t.Helper()
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java not found on PATH")
	}
	want, err := os.ReadFile(filepath.Join(linesDir, "lines.out"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(java, "-XX:-UsePerfData", "-Xverify:all", "-cp", out+string(os.PathListSeparator)+lib, "lines.LinesKt")
	cmd.Env = append(os.Environ(), "JAVA_TOOL_OPTIONS=", "_JAVA_OPTIONS=")
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("java: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("output mismatch\n%s", diff(string(want), string(got)))
	}
}

// lineTables returns the line table of each method of the classes in
// dir but the copies of inline functions, by class, name and descriptor:
// the line of each entry, one to a line; and by class, the lines of a
// coroutine's @DebugMetadata.
func lineTables(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".class") || strings.Contains(path, "$$inlined$") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		ms, err := cf.ReadMethods(data)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		for _, m := range ms {
			if m.Code == nil {
				continue
			}
			var b strings.Builder
			for _, l := range m.Lines {
				fmt.Fprintln(&b, l[1])
			}
			out[m.Class+"."+m.Name+m.Desc] = b.String()
		}
		info, err := cf.Parse(data)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		if md := info.DebugMetadata; md != nil {
			// A coroutine's: the lines of its suspension points and the
			// next lines, which come from the line table.
			out[info.Name+" @DebugMetadata"] = "l=" + strings.Join(md["l"], ",") + "\nnl=" + strings.Join(md["nl"], ",") + "\n"
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

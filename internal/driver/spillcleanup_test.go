package driver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// The tests here compile testdata/spillcleanup/cleanup.kt and compare,
// at each suspension point of its state machines, the continuation's
// fields that the point saves locals in and those it clears, storing
// null in a reference field that a point before it used, so that the
// suspended coroutine doesn't keep a dead object (kotlinc's
// CoroutineTransformerMethodVisitor.spillVariables), with kotlinc 2.5's.
// kotlinc.txt is kotlinc 2.5.0's, which TestSpillCleanupKotlinc checks
// where kotlinc is on the PATH.

const spillCleanupDir = "../../testdata/spillcleanup"

// TestSpillCleanup compiles cleanup.kt with kc: its points must save and
// clear the fields kotlinc.txt lists, and it must print cleanup.out.
func TestSpillCleanup(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	out := t.TempDir()
	kcCompiler(lib)(t, out, nil, filepath.Join(spillCleanupDir, "cleanup.kt"))
	runSpillCleanup(t, out, lib)
	compareSpills(t, readSpills(t), dumpSpills(t, out))
}

// TestSpillCleanupKotlinc checks that kotlinc.txt is what kotlinc's
// classes of cleanup.kt dump. With KC_WRITE_SPILLS=1 it writes it.
func TestSpillCleanupKotlinc(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	out := t.TempDir()
	args := []string{"-nowarn", "-cp", lib, "-d", out, filepath.Join(spillCleanupDir, "cleanup.kt")}
	if b, err := compileKotlinc(t, kotlinc, nil, args...); err != nil {
		t.Fatalf("kotlinc: %v\n%s", err, b)
	}
	runSpillCleanup(t, out, lib)
	got := dumpSpills(t, out)
	if os.Getenv("KC_WRITE_SPILLS") != "" {
		if err := os.WriteFile(filepath.Join(spillCleanupDir, "kotlinc.txt"), []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	compareSpills(t, readSpills(t), got)
}

func readSpills(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(spillCleanupDir, "kotlinc.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func compareSpills(t *testing.T, want, got []string) {
	t.Helper()
	if !slices.Equal(want, got) {
		t.Errorf("suspension points differ from kotlinc.txt\n%s", diff(strings.Join(want, "\n")+"\n", strings.Join(got, "\n")+"\n"))
	}
}

// runSpillCleanup runs cleanup.kt, compiled to out, with the standard
// library lib and -Xverify:all: it must print cleanup.out.
func runSpillCleanup(t *testing.T, out, lib string) {
	t.Helper()
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java not found on PATH")
	}
	want, err := os.ReadFile(filepath.Join(spillCleanupDir, "cleanup.out"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(java, "-XX:-UsePerfData", "-Xverify:all", "-cp", out+string(os.PathListSeparator)+lib, "cleanup.CleanupKt")
	cmd.Env = append(os.Environ(), "JAVA_TOOL_OPTIONS=", "_JAVA_OPTIONS=")
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("java: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("output mismatch\n%s", diff(string(want), string(got)))
	}
}

// spillField matches the continuation's fields that hold saved locals.
var spillField = regexp.MustCompile(`^[LIJFD]\$\d+$`)

// dumpSpills returns a line for each suspension point of the classes in
// dir, sorted: the method, the label the point sets, the fields it saves
// locals in and those it stores null in.
func dumpSpills(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(dir, func(path string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || !strings.HasSuffix(path, ".class") {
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
			insns, err := m.Decode()
			if err != nil {
				return fmt.Errorf("%s.%s: %v", path, m.Name, err)
			}
			out = append(out, spillLines(m.Class+"."+m.Name, insns)...)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// spillLines returns the lines of dumpSpills of a method's code: a point
// is the stores of spill fields before a store of a constant label, and
// those of null in a stub that a goto among them jumps to and that jumps
// back after it, as kc's clears fields that only a backward branch needs.
func spillLines(method string, insns []cf.Insn) []string {
	at := map[int]int{}
	for i := range insns {
		at[insns[i].Off] = i
	}
	var out []string
	var saves, nulls []string
	for i := range insns {
		in := &insns[i]
		if in.Op == cf.GOTO && i+1 < len(insns) {
			nulls = append(nulls, stubNulls(insns, at[in.Target], insns[i+1].Off)...)
		}
		if in.Op != cf.PUTFIELD || i == 0 {
			continue
		}
		prev := &insns[i-1]
		switch {
		case spillField.MatchString(in.Name):
			if prev.Op == cf.ACONST_NULL {
				nulls = append(nulls, in.Name)
			} else {
				saves = append(saves, in.Name)
			}
		case in.Name == "label" && in.Desc == "I":
			n, ok := intConst(prev)
			if !ok {
				continue
			}
			slices.Sort(saves)
			slices.Sort(nulls)
			out = append(out, fmt.Sprintf("%s label=%d save=%s null=%s", method, n, strings.Join(saves, ","), strings.Join(nulls, ",")))
			saves, nulls = nil, nil
		}
	}
	return out
}

// stubNulls returns the fields that the code from insns[i] stores null in
// before it jumps to offset back, if that is all it does.
func stubNulls(insns []cf.Insn, i, back int) []string {
	var nulls []string
	for ; i+2 < len(insns); i += 3 {
		if insns[i].Op == cf.GOTO {
			break
		}
		if insns[i+1].Op != cf.ACONST_NULL || insns[i+2].Op != cf.PUTFIELD || !spillField.MatchString(insns[i+2].Name) {
			return nil
		}
		nulls = append(nulls, insns[i+2].Name)
	}
	if i < len(insns) && insns[i].Op == cf.GOTO && insns[i].Target == back {
		return nulls
	}
	return nil
}

// intConst returns the int an instruction pushes, if it pushes a
// constant one.
func intConst(in *cf.Insn) (int64, bool) {
	switch {
	case in.Op >= cf.ICONST_M1 && in.Op <= cf.ICONST_5:
		return int64(in.Op) - int64(cf.ICONST_0), true
	case in.Op == cf.BIPUSH, in.Op == cf.SIPUSH:
		return in.Int, true
	case (in.Op == cf.LDC || in.Op == cf.LDC_W) && in.Const == cf.ConstInt:
		return in.Int, true
	}
	return 0, false
}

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

const stateMachineDir = "../../testdata/statemachine"

// TestStateMachineLayout compiles testdata/statemachine/layout.kt with kc
// and with kotlinc, and compares the layout of their state machines
// (kotlinc's CoroutineTransformerMethodVisitor): the code from the entry
// to the dispatch on the continuation's label, the number of cases and
// NOPs, and the line table as a sequence of lines, which has the
// function's line at the dispatch, at each return of COROUTINE_SUSPENDED
// and at the throw of a label no case takes, and the next line, or the
// point's, where the code after a suspension point goes on. kc's program
// must run under verification and print layout.out.
func TestStateMachineLayout(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	src := filepath.Join(stateMachineDir, "layout.kt")
	kc := t.TempDir()
	kcCompiler(lib)(t, kc, nil, src)
	runStateMachine(t, kc, lib)
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	ref := t.TempDir()
	if out, err := compileKotlinc(t, kotlinc, nil, "-nowarn", "-cp", lib, "-d", ref, src); err != nil {
		t.Fatalf("kotlinc: %v\n%s", err, out)
	}
	want, got := stateMachines(t, ref), stateMachines(t, kc)
	if len(want) == 0 {
		t.Fatal("no state machines in kotlinc's classes")
	}
	if !slices.Equal(want, got) {
		t.Errorf("state machines differ from kotlinc's\n%s", diff(strings.Join(want, "\n")+"\n", strings.Join(got, "\n")+"\n"))
	}
}

func runStateMachine(t *testing.T, out, lib string) {
	t.Helper()
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java not found on PATH")
	}
	want, err := os.ReadFile(filepath.Join(stateMachineDir, "layout.out"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(java, "-XX:-UsePerfData", "-Xverify:all", "-cp", out+string(os.PathListSeparator)+lib, "layout.LayoutKt")
	cmd.Env = append(os.Environ(), "JAVA_TOOL_OPTIONS=", "_JAVA_OPTIONS=")
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("java: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("output mismatch\n%s", diff(string(want), string(got)))
	}
}

// stateMachines returns, sorted, a line for each state machine of the
// classes in dir: a method that calls getCOROUTINE_SUSPENDED and
// dispatches on a continuation's label.
func stateMachines(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".class") {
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
			if l, ok := stateMachine(m, insns); ok {
				out = append(out, l)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// stateMachine describes a state machine: the instructions from the call
// of getCOROUTINE_SUSPENDED to the dispatch (by opcode, or by the name
// of the field or method, but not by local: kc numbers them in
// another order), the dispatch's cases, the
// number of NOPs and the lines of the line table in order.
func stateMachine(m *cf.Method, insns []cf.Insn) (string, bool) {
	entry := slices.IndexFunc(insns, func(in cf.Insn) bool {
		return in.Op == cf.INVOKESTATIC && in.Name == "getCOROUTINE_SUSPENDED"
	})
	if entry < 0 {
		return "", false
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s.%s%s:", m.Class, m.Name, m.Desc)
	dispatch := false
	for _, in := range insns[entry+1:] {
		if in.Op == cf.TABLESWITCH {
			fmt.Fprintf(&b, " tableswitch(%d)", len(in.Targets))
			dispatch = true
			break
		}
		switch in.Op {
		case cf.GETFIELD, cf.PUTFIELD, cf.GETSTATIC, cf.INVOKESTATIC, cf.INVOKEVIRTUAL, cf.INVOKESPECIAL, cf.INVOKEINTERFACE:
			fmt.Fprintf(&b, " %s", in.Name)
		default:
			fmt.Fprintf(&b, " %#x", in.Op)
		}
		if in.Op == cf.GOTO || in.Op == cf.ATHROW || in.Op == cf.ARETURN {
			break
		}
	}
	if !dispatch {
		return "", false
	}
	nops := 0
	for _, in := range insns {
		if in.Op == cf.NOP {
			nops++
		}
	}
	fmt.Fprintf(&b, " nops=%d lines=", nops)
	for i, l := range m.Lines {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprint(&b, l[1])
	}
	return b.String(), true
}

// compareDispatches checks that each state machine of want, kotlinc's,
// that got, kc's, has too goes from the entry to the dispatch as
// kotlinc's (see stateMachine), but in the copies of a library's
// templates ($$inlined$), whose copied code differs (see
// docs/unsupported.md, Inlining).
func compareDispatches(t *testing.T, want, got []string) {
	t.Helper()
	dispatches := func(ls []string) map[string]string {
		m := map[string]string{}
		for _, l := range ls {
			name, rest, _ := strings.Cut(l, ": ")
			d, _, _ := strings.Cut(rest, " nops=")
			m[name] = d
		}
		return m
	}
	w, g := dispatches(want), dispatches(got)
	for _, name := range slices.Sorted(maps.Keys(w)) {
		if d, ok := g[name]; ok && d != w[name] && !strings.Contains(name, "$$inlined$") {
			t.Errorf("%s: dispatch %s, want %s", name, d, w[name])
		}
	}
}

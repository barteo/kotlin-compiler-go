package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// icModule is a module of an incremental test: its files in a directory,
// compiled incrementally into an output directory kept from step to step.
type icModule struct {
	t        *testing.T
	src, out string
	state    string
	opts     Options
}

func newICModule(t *testing.T, opts Options) *icModule {
	m := &icModule{t: t, src: t.TempDir(), out: t.TempDir(), state: t.TempDir(), opts: opts}
	return m
}

func (m *icModule) write(name, text string) {
	m.t.Helper()
	p := filepath.Join(m.src, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		m.t.Fatal(err)
	}
}

func (m *icModule) remove(name string) {
	m.t.Helper()
	if err := os.Remove(filepath.Join(m.src, name)); err != nil {
		m.t.Fatal(err)
	}
}

func (m *icModule) paths() []string { return sources(m.t, m.src) }

// relPaths returns paths relative to the module's directory.
func (m *icModule) relPaths(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i], _ = filepath.Rel(m.src, p)
	}
	return out
}

// compile compiles the module incrementally and clean, and requires the
// same classes and diagnostics. It returns the incremental compile's
// stats and its error.
func (m *icModule) compile() (*ICStats, error) {
	m.t.Helper()
	paths := m.paths()
	stats := &ICStats{}
	opts := m.opts
	opts.OutDir, opts.ICDir, opts.ICStats = m.out, m.state, stats
	warns, err := CompileWarnings(paths, opts)
	clean := m.opts
	clean.OutDir = m.t.TempDir()
	cleanWarns, cleanErr := CompileWarnings(paths, clean)
	if (err == nil) != (cleanErr == nil) {
		m.t.Fatalf("incremental compile: %v\nclean compile: %v", err, cleanErr)
	}
	if err != nil {
		// An incremental compile stops at the first round with errors,
		// which may find only some of them.
		for _, line := range strings.Split(err.Error(), "\n") {
			if !strings.Contains(cleanErr.Error(), line) {
				m.t.Fatalf("incremental compile: %v\nclean compile: %v", err, cleanErr)
			}
		}
		return stats, err
	}
	if got, want := diagText(warns), diagText(cleanWarns); got != want {
		m.t.Errorf("incremental compile's warnings:\n%s\nclean compile's:\n%s", got, want)
	}
	if d := diffTrees(readTree(m.t, clean.OutDir), readTree(m.t, m.out)); d != "" {
		m.t.Errorf("incremental compile (%s) differs from clean: %s", m.describe(stats), d)
		if dump := os.Getenv("KC_IC_DUMP"); dump != "" {
			os.RemoveAll(dump)
			os.CopyFS(filepath.Join(dump, "clean"), os.DirFS(clean.OutDir))
			os.CopyFS(filepath.Join(dump, "incremental"), os.DirFS(m.out))
		}
	}
	return stats, nil
}

func diagText(ds []*syntax.Error) string {
	var b strings.Builder
	for _, d := range ds {
		fmt.Fprintln(&b, d.Error())
	}
	return b.String()
}

func (m *icModule) describe(s *ICStats) string {
	if s.Whole != "" {
		return "whole: " + s.Whole
	}
	var rounds []string
	for _, r := range s.Rounds {
		rounds = append(rounds, strings.Join(m.relPaths(r), ","))
	}
	return "rounds: " + strings.Join(rounds, " | ")
}

// compiled returns the files an incremental compile compiled, by name,
// sorted, or nil if it compiled them all.
func (m *icModule) compiled(s *ICStats) []string {
	if s.Whole != "" {
		return nil
	}
	var out []string
	for _, r := range s.Rounds {
		out = append(out, m.relPaths(r)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// icStep is a step of an incremental test: files to write ("" removes
// one), and the files the compile is expected to compile, or nil for all
// of them, or "-" for none, or "error" if it is expected to fail.
type icStep struct {
	name   string
	files  map[string]string
	expect []string
}

func runICSteps(t *testing.T, opts Options, steps []icStep) {
	m := newICModule(t, opts)
	for i, s := range steps {
		for name, text := range s.files {
			if text == "" {
				m.remove(name)
			} else {
				m.write(name, text)
			}
		}
		stats, err := m.compile()
		if t.Failed() {
			t.Fatalf("step %d (%s): %s", i, s.name, m.describe(stats))
		}
		if i == 0 {
			continue
		}
		switch {
		case slices.Equal(s.expect, []string{"error"}):
			if err == nil {
				t.Fatalf("step %d (%s): compiled", i, s.name)
			}
		case err != nil:
			t.Fatalf("step %d (%s): %v", i, s.name, err)
		case slices.Equal(s.expect, []string{"-"}):
			if !stats.Unchanged {
				t.Errorf("step %d (%s): %s, want nothing compiled", i, s.name, m.describe(stats))
			}
		case s.expect == nil:
			if stats.Whole == "" {
				t.Errorf("step %d (%s): %s, want whole", i, s.name, m.describe(stats))
			}
		default:
			if got := m.compiled(stats); !slices.Equal(got, s.expect) {
				t.Errorf("step %d (%s): compiled %v (%s), want %v", i, s.name, got, m.describe(stats), s.expect)
			}
		}
	}
}

func icOptions(t *testing.T) Options {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	return Options{ClassPath: []string{lib}, ModuleName: "m", Jobs: 4}
}

// padding are files no edit affects, so an edit's files are fewer than
// half the module's.
func padding(n int) map[string]string {
	files := map[string]string{}
	for i := range n {
		files[fmt.Sprintf("pad/Pad%d.kt", i)] = fmt.Sprintf("package pad\n\nclass Pad%d { fun f() = %d }\n", i, i)
	}
	return files
}

func with(base map[string]string, more map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range more {
		out[k] = v
	}
	return out
}

func TestIncremental(t *testing.T) {
	opts := icOptions(t)
	tests := []struct {
		name  string
		steps []icStep
	}{
		{"body edit", []icStep{
			{"base", with(padding(6), map[string]string{
				"a/A.kt": "package a\n\nfun a(): Int { return 1 }\n",
				"b/B.kt": "package b\n\nimport a.a\n\nfun b(): Int { return a() + 1 }\n",
			}), nil},
			{"edit a's body", map[string]string{"a/A.kt": "package a\n\nfun a(): Int { return 2 }\n"}, []string{"a/A.kt"}},
			{"nothing", nil, []string{"-"}},
		}},
		{"signature edit", []icStep{
			{"base", with(padding(6), map[string]string{
				"a/A.kt": "package a\n\nfun a(): Int = 1\n",
				"b/B.kt": "package b\n\nimport a.a\n\nfun b() = a() + 1\n",
				"c/C.kt": "package c\n\nimport b.b\n\nfun c() = b() * 2\n",
				"d/D.kt": "package d\n\nfun d() = 4\n",
			}), nil},
			{"a returns Long", map[string]string{"a/A.kt": "package a\n\nfun a(): Long = 1L\n"}, []string{"a/A.kt", "b/B.kt", "c/C.kt"}},
		}},
		{"inline body edit", []icStep{
			{"base", with(padding(6), map[string]string{
				"a/A.kt": "package a\n\ninline fun twice(f: () -> Unit) { f(); f() }\n",
				"b/B.kt": "package b\n\nimport a.twice\n\nfun b() { twice { println(1) } }\n",
				"c/C.kt": "package c\n\nfun c() = 3\n",
			}), nil},
			{"three times", map[string]string{"a/A.kt": "package a\n\ninline fun twice(f: () -> Unit) { f(); f(); f() }\n"}, []string{"a/A.kt", "b/B.kt"}},
		}},
		{"const edit", []icStep{
			{"base", with(padding(6), map[string]string{
				"a/A.kt": "package a\n\nconst val N = 1\n",
				"b/B.kt": "package b\n\nimport a.N\n\nfun b() = N + 1\n",
			}), nil},
			{"N = 2", map[string]string{"a/A.kt": "package a\n\nconst val N = 2\n"}, []string{"a/A.kt", "b/B.kt"}},
		}},
		{"const of an unchecked file", []icStep{
			{"base", with(padding(6), map[string]string{
				"a/A.kt": "package a\n\ninterface Ch {\n    companion object {\n        const val U: Int = Int.MAX_VALUE\n    }\n}\n",
				"b/B.kt": "package b\n\nimport a.Ch\n\nfun b(n: Int) = if (n == Ch.U) \"x\" else \"y\"\n",
			}), nil},
			{"edit b", map[string]string{"b/B.kt": "package b\n\nimport a.Ch\n\nfun b(n: Int) = if (n == Ch.U) \"z\" else \"y\"\n"}, []string{"b/B.kt"}},
		}},
		{"var to val, assigned elsewhere", []icStep{
			{"base", with(padding(6), map[string]string{
				"a/A.kt": "package a\n\nobject O {\n    var v = false\n}\n",
				"b/B.kt": "package b\n\nfun b() {\n    a.O.v = true\n}\n",
			}), nil},
			{"val", map[string]string{"a/A.kt": "package a\n\nobject O {\n    val v = false\n}\n"}, []string{"error"}},
		}},
		{"file removed", []icStep{
			{"base", with(padding(6), map[string]string{
				"a/A.kt": "package a\n\nclass A\nclass A2\n",
				"b/B.kt": "package b\n\nfun b() = 2\n",
			}), nil},
			{"remove a", map[string]string{"a/A.kt": ""}, []string{}},
			{"add it back", map[string]string{"a/A.kt": "package a\n\nclass A\n"}, []string{"a/A.kt"}},
		}},
		{"class moved", []icStep{
			{"base", with(padding(6), map[string]string{
				"a/A.kt": "package a\n\nclass A { fun f() = 1 }\nclass B\n",
				"a/B.kt": "package a\n\nfun use() = A().f()\n",
			}), nil},
			{"move B", map[string]string{"a/A.kt": "package a\n\nclass A { fun f() = 1 }\n", "a/C.kt": "package a\n\nclass B\n"}, []string{"a/A.kt", "a/C.kt"}},
		}},
		{"error then fix", []icStep{
			{"base", with(padding(6), map[string]string{
				"a/A.kt": "package a\n\nfun a() = 1\n",
				"b/B.kt": "package b\n\nfun b() = a.a()\n",
			}), nil},
			{"break", map[string]string{"a/A.kt": "package a\n\nfun a() = undefined\n"}, []string{"error"}},
			{"fix", map[string]string{"a/A.kt": "package a\n\nfun a() = 2\n"}, []string{"a/A.kt"}},
		}},
		{"warnings replayed", []icStep{
			{"base", with(padding(6), map[string]string{
				"a/A.kt": "package a\n\nfun a(x: String) = x!!\n",
				"b/B.kt": "package b\n\nfun b(): Int { val unused = 1; return 2 }\n",
			}), nil},
			{"edit b", map[string]string{"b/B.kt": "package b\n\nfun b(): Int { val unused = 1; return 3 }\n"}, []string{"b/B.kt"}},
		}},
		{"sealed subclass added", []icStep{
			{"base", with(padding(8), map[string]string{
				"s/S.kt": "package s\n\nsealed interface S\nclass X : S\n",
				"s/Y.kt": "package s\n\nclass Y : S\n",
				"u/U.kt": "package u\n\nimport s.*\n\nfun u(s: S) = when (s) { is X -> 1; is Y -> 2 }\n",
			}), nil},
			{"add Z", map[string]string{"s/Z.kt": "package s\n\nclass Z : S\n"}, []string{"error"}},
			{"handle Z", map[string]string{"u/U.kt": "package u\n\nimport s.*\n\nfun u(s: S) = when (s) { is X -> 1; is Y -> 2; is Z -> 3 }\n"}, []string{"s/S.kt", "s/Y.kt", "s/Z.kt", "u/U.kt"}},
		}},
		{"inferred chain", []icStep{
			{"base", with(padding(8), map[string]string{
				"a/A.kt": "package a\n\nfun a() = 1\n",
				"b/B.kt": "package b\n\nfun b() = a.a()\n",
				"c/C.kt": "package c\n\nfun c() = b.b()\n",
				"d/D.kt": "package d\n\nfun d() = c.c().toString()\n",
			}), nil},
			{"a is a String", map[string]string{"a/A.kt": "package a\n\nfun a() = \"x\"\n"}, []string{"a/A.kt", "b/B.kt", "c/C.kt", "d/D.kt"}},
		}},
		{"supertype member", []icStep{
			{"base", with(padding(8), map[string]string{
				"a/I.kt": "package a\n\ninterface I { fun f(): Int = 1 }\n",
				"b/C.kt": "package b\n\nclass C : a.I\n",
				"c/U.kt": "package c\n\nfun u() = b.C().f()\n",
			}), nil},
			{"add g", map[string]string{"a/I.kt": "package a\n\ninterface I { fun f(): Int = 1\n fun g(): Int = 2 }\n"}, []string{"a/I.kt", "b/C.kt"}},
			{"use g", map[string]string{"c/U.kt": "package c\n\nfun u() = b.C().g()\n"}, []string{"c/U.kt"}},
		}},
		{"multifile", []icStep{
			{"base", with(padding(8), map[string]string{
				"m/A.kt": "@file:JvmMultifileClass\n@file:JvmName(\"Util\")\npackage m\n\nfun a() = 1\n",
				"m/B.kt": "@file:JvmMultifileClass\n@file:JvmName(\"Util\")\npackage m\n\nfun b() = 2\n",
				"u/U.kt": "package u\n\nfun u() = m.a() + m.b()\n",
			}), nil},
			{"edit a's body", map[string]string{"m/A.kt": "@file:JvmMultifileClass\n@file:JvmName(\"Util\")\npackage m\n\nfun a(): Int { return 3 }\n"}, []string{"m/A.kt", "m/B.kt"}},
			{"add c", map[string]string{"m/B.kt": "@file:JvmMultifileClass\n@file:JvmName(\"Util\")\npackage m\n\nfun b() = 2\nfun c() = 3\n"}, []string{"m/A.kt", "m/B.kt"}},
		}},
		{"overload added", []icStep{
			{"base", with(padding(8), map[string]string{
				"a/A.kt": "package a\n\nfun f(x: Any) = 1\n",
				"b/B.kt": "package b\n\nimport a.f\n\nfun b() = f(\"s\")\n",
			}), nil},
			{"f(String)", map[string]string{"a/A2.kt": "package a\n\nfun f(x: String) = 2\n"}, []string{"a/A.kt", "a/A2.kt", "b/B.kt"}},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			runICSteps(t, opts, tt.steps)
		})
	}
}

// TestIncrementalWhole compiles everything again where the state can't be
// trusted: after an interrupted compile, with other options, and with the
// output directory changed by something else.
func TestIncrementalWhole(t *testing.T) {
	opts := icOptions(t)
	for _, tc := range []struct {
		name   string
		reason string
		before func(m *icModule)
	}{
		{"interrupted", "no state", func(m *icModule) {
			// A compile that began to change the output directory.
			if err := os.WriteFile(filepath.Join(m.state, "in-progress"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"options changed", "options", func(m *icModule) { m.opts.ModuleName = "other" }},
		{"output changed", "outputs: ", func(m *icModule) {
			p := filepath.Join(m.out, "a", "AKt.class")
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, append(b, 0), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"output removed", "outputs: ", func(m *icModule) {
			if err := os.Remove(filepath.Join(m.out, "b", "BKt.class")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newICModule(t, opts)
			for name, text := range with(padding(6), map[string]string{
				"a/A.kt": "package a\n\nfun a() = 1\n",
				"b/B.kt": "package b\n\nfun b() = a.a()\n",
			}) {
				m.write(name, text)
			}
			if _, err := m.compile(); err != nil {
				t.Fatal(err)
			}
			tc.before(m)
			m.write("a/A.kt", "package a\n\nfun a() = 2\n")
			stats, err := m.compile()
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(stats.Whole, tc.reason) {
				t.Errorf("compiled %s, want all files: %s", m.describe(stats), tc.reason)
			}
			// The next compile is incremental again.
			m.write("a/A.kt", "package a\n\nfun a() = 3\n")
			if stats, err = m.compile(); err != nil {
				t.Fatal(err)
			}
			if stats.Whole != "" {
				t.Errorf("after the whole compile, compiled %s", m.describe(stats))
			}
		})
	}
}

package lower

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/psimode"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// TestCompileSame checks that Compile lowers the compile-mode tree of
// every test file psi parses without errors to the AST, positions
// included, and the errors that File gives for the full tree.
func TestCompileSame(t *testing.T) {
	var files []string
	for _, root := range []string{"../../testdata", "../../psi/testdata/src"} {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".kt") {
				files = append(files, path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(files) == 0 {
		t.Fatal("no test files")
	}
	var p psi.Parser
	c := Compiler{Declined: map[psi.Kind]int{}}
	checked := 0
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if d := compileDiff(&p, &c, path, string(b)); d != "" {
			t.Errorf("%s: %s", path, d)
		}
		checked++
	}
	t.Logf("%d files", checked)
	logDeclines(t, c.Declined)
}

// logDeclines logs the files the bottom-up lowering declined, by kind.
func logDeclines(t testing.TB, d map[psi.Kind]int) {
	type kc struct {
		k psi.Kind
		n int
	}
	var ks []kc
	total := 0
	for k, n := range d {
		ks = append(ks, kc{k, n})
		total += n
	}
	sort.Slice(ks, func(i, j int) bool { return ks[i].n > ks[j].n || ks[i].n == ks[j].n && ks[i].k < ks[j].k })
	var b strings.Builder
	for _, x := range ks {
		fmt.Fprintf(&b, " %s:%d", x.k, x.n)
	}
	t.Logf("%d declined:%s", total, b.String())
}

// compileDiff describes how Compile of the compile tree of src, and
// Compiler.File of src, differ from File of its full tree, or returns ""
// when they agree or the full parse has diagnostics.
func compileDiff(p *psi.Parser, c *Compiler, path, src string) string {
	full := psi.Parse(path, src)
	cf, cerrs, ok := c.File(path, src)
	if ok != (len(full.Diagnostics()) == 0) {
		return fmt.Sprintf("Compiler.File's ok is %v, with diagnostics %v", ok, full.Diagnostics())
	}
	if !ok {
		return ""
	}
	want, _, werrs := File(full)
	if a, b := errorList(werrs), errorList(cerrs); a != b {
		return fmt.Sprintf("Compiler.File's errors differ:\nFile:     %s\nCompiler: %s", a, b)
	}
	if (want == nil) != (cf == nil) {
		return fmt.Sprintf("File gives %v, Compiler.File %v", want != nil, cf != nil)
	}
	if want != nil {
		if d := syntax.Diff(want, cf, false); d != "" {
			return "Compiler.File's AST differs:\n" + d
		}
	}
	snap, _ := p.ParseOptions(path, src, psimode.Options{Compile: true})
	if ds := snap.Diagnostics(); len(ds) > 0 {
		return fmt.Sprintf("compile mode reports %v", ds[0])
	}
	got, gerrs := Compile(snap)
	if a, b := errorList(werrs), errorList(gerrs); a != b {
		return fmt.Sprintf("errors differ:\nFile:    %s\nCompile: %s", a, b)
	}
	if want == nil || got == nil {
		if (want == nil) != (got == nil) {
			return fmt.Sprintf("File gives %v, Compile %v", want != nil, got != nil)
		}
		return ""
	}
	if d := syntax.Diff(want, got, false); d != "" {
		return "ASTs differ:\n" + d
	}
	return ""
}

func errorList(errs []*syntax.Error) string {
	var b strings.Builder
	for _, e := range errs {
		fmt.Fprintf(&b, "%v; ", e)
	}
	return b.String()
}

// FuzzCompileSame is TestCompileSame on generated sources.
func FuzzCompileSame(f *testing.F) {
	for _, s := range []string{
		"fun f() = 1\n",
		"class A { val x = 1 /* c */\n// d\n+ 2 }\n",
		"fun g() { a\n/* x /* y */ */\n(b) }\n",
		"val l = { x: Int -> x }\nfun h() = when (val y = 1) { else -> -y }\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		var p psi.Parser
		var c Compiler
		if d := compileDiff(&p, &c, "F.kt", src); d != "" {
			t.Error(d)
		}
	})
}

// TestDeclineReport lists where the bottom-up lowering declines the
// valid files of the corpus in KC_DECLINES (a directory): for work on it.
func TestDeclineReport(t *testing.T) {
	root := os.Getenv("KC_DECLINES")
	if root == "" {
		t.Skip("KC_DECLINES not set")
	}
	debugDeclines = true
	defer func() { debugDeclines = false }()
	var c Compiler
	var path, src string
	c.declines = func(d buDecline) {
		line := strings.Count(src[:d.at], "\n") + 1
		text := src[d.at:]
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[:i]
		}
		if len(text) > 60 {
			text = text[:60]
		}
		t.Logf("%s:%d %s%s | %s", path, line, d.kind, d.why, text)
	}
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".kt") {
			b, _ := os.ReadFile(p)
			path, src = p, string(b)
			if os.Getenv("KC_DECLINES_VALID") != "" {
				f, _, errs := File(psi.Parse(p, src))
				if len(errs) > 0 || f == nil || len(f.Errors) > 0 {
					return nil
				}
			}
			c.File(path, src)
		}
		return err
	})
}

// FuzzBottomUpSame checks, from the test files, which the bottom-up
// lowering covers, rather than from fragments, that Compiler.File lowers
// as it does top-down: the same AST and errors, or a decline.
func FuzzBottomUpSame(f *testing.F) {
	for _, root := range []string{"../../testdata", "../../psi/testdata/src"} {
		filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".kt") {
				if b, err := os.ReadFile(path); err == nil && len(b) < 4096 {
					f.Add(string(b))
				}
			}
			return err
		})
	}
	f.Fuzz(func(t *testing.T, src string) {
		var bu Compiler
		td := Compiler{TopDown: true}
		got, gerrs, gok := bu.File("F.kt", src)
		want, werrs, wok := td.File("F.kt", src)
		if gok != wok {
			t.Fatalf("ok is %v, top-down %v", gok, wok)
		}
		if a, b := errorList(werrs), errorList(gerrs); a != b {
			t.Fatalf("errors differ:\ntop-down:  %s\nbottom-up: %s", a, b)
		}
		if (want == nil) != (got == nil) {
			t.Fatalf("top-down gives %v, bottom-up %v", want != nil, got != nil)
		}
		if len(werrs) > 0 || want == nil {
			// Such a file is lowered again by File; Diff can't match the
			// maps' keys of declarations an error dropped.
			return
		}
		if d := syntax.Diff(want, got, false); d != "" {
			t.Error("ASTs differ:\n" + d)
		}
	})
}

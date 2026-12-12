package lower

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/psimode"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

type benchFile struct{ path, src string }

// benchCorpus reads every .kt file under the directories $KC_BENCH_CORPUS
// lists (separated as in PATH), or under testdata when it is unset, that
// both frontends accept, so each benchmark parses the same valid inputs.
func benchCorpus(b *testing.B) ([]benchFile, int64) {
	b.Helper()
	roots := filepath.SplitList(os.Getenv("KC_BENCH_CORPUS"))
	if len(roots) == 0 {
		roots = []string{"../../testdata"}
	}
	var files []benchFile
	var size int64
	for _, root := range roots {
		if err := walkCorpus(root, &files, &size); err != nil {
			b.Fatal(err)
		}
	}
	if len(files) == 0 {
		b.Fatalf("no .kt files both frontends accept under %s", strings.Join(roots, ", "))
	}
	return files, size
}

func walkCorpus(root string, files *[]benchFile, size *int64) error {
	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".kt") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(data)
		if _, errs := syntax.Parse(path, src); len(errs) > 0 {
			return nil
		}
		if _, _, errs := File(psi.Parse(path, src)); len(errs) > 0 {
			return nil
		}
		*files = append(*files, benchFile{path, src})
		*size += int64(len(src))
		return nil
	})
}

// BenchmarkFrontends compares the two paths the driver's parser can take
// (internal/driver/driver.go): kc's own parser, and psi.Parse followed by
// lowering. Each iteration parses the whole corpus.
func BenchmarkFrontends(b *testing.B) {
	files, size := benchCorpus(b)
	b.Logf("%d files, %d bytes", len(files), size)
	run := func(name string, parse func(benchFile)) {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(size)
			b.ReportAllocs()
			for b.Loop() {
				for _, f := range files {
					parse(f)
				}
			}
		})
	}
	run("syntax", func(f benchFile) { syntax.Parse(f.path, f.src) })
	run("psi", func(f benchFile) { psi.Parse(f.path, f.src) })
	// A reused psi.Parser keeps its construction buffers between files, as
	// a single-threaded caller such as a linter worker can.
	var parser psi.Parser
	run("psi-reused", func(f benchFile) { parser.Parse(f.path, f.src) })
	run("psi+lower", func(f benchFile) { File(psi.Parse(f.path, f.src)) })
	// psi-compile is the path that is to replace syntax: a reused
	// psi.Parser in compile mode and Compile, with the full parse and File
	// for a file with syntax errors. It must be no slower than syntax and
	// allocate no more (docs/psi.md).
	compile := Compiler{Declined: map[psi.Kind]int{}}
	run("psi-compile", func(f benchFile) { compileFile(&compile, f.path, f.src, nil) })
	logDeclines(b, compile.Declined)
	// psi-topdown is psi-compile with no bottom-up lowering.
	topDown := Compiler{TopDown: true}
	run("psi-topdown", func(f benchFile) { compileFile(&topDown, f.path, f.src, nil) })
}

// compileFile lowers src as the driver is to: Compiler.File, or, when
// it has syntax errors, the full parse and File. It adds the stages'
// times to st when st isn't nil.
func compileFile(c *Compiler, path, src string, st *stageTimes) *syntax.File {
	f, _, ok, fst, tr, lo := c.file(path, src)
	if st != nil {
		st.add(fst)
		st.tree += tr
		st.lower += lo
	}
	if ok {
		return f
	}
	if st != nil {
		st.fallbacks++
	}
	s, fst := new(psi.Parser).ParseMeasured(path, src)
	t := time.Now()
	f, _, _ = File(s)
	if st != nil {
		st.add(fst)
		st.lower += time.Since(t)
	}
	return f
}

// stageTimes sums the stages of psi-compile over a benchmark.
type stageTimes struct {
	psi.ParseStages
	tree, lower time.Duration
	fallbacks   int
}

func (st *stageTimes) add(f psi.ParseStages) {
	st.Lex += f.Lex
	st.Events += f.Events
	st.Publish += f.Publish
	st.Positions += f.Positions
}

// BenchmarkFrontendStages reports where the psi-compile path of
// BenchmarkFrontends spends its time, in milliseconds per pass over the
// corpus: psi's stages (psi.ParseStages) and lowering.
func BenchmarkFrontendStages(b *testing.B) {
	files, size := benchCorpus(b)
	b.SetBytes(size)
	b.ReportAllocs()
	var c Compiler
	var st stageTimes
	n := 0
	for b.Loop() {
		n++
		for _, f := range files {
			compileFile(&c, f.path, f.src, &st)
		}
	}
	ms := func(d time.Duration) float64 { return float64(d) / float64(n) / float64(time.Millisecond) }
	b.ReportMetric(ms(st.Lex), "lex-ms/op")
	b.ReportMetric(ms(st.Events), "events-ms/op")
	b.ReportMetric(ms(st.Publish), "publish-ms/op")
	b.ReportMetric(ms(st.Positions), "positions-ms/op")
	b.ReportMetric(ms(st.tree), "tree-ms/op")
	b.ReportMetric(ms(st.lower), "lower-ms/op")
	b.ReportMetric(float64(st.fallbacks)/float64(n), "fallbacks/op")
}

// BenchmarkRecovery compares the driver's recovery of a file kc's parser
// rejects, psi.Parse followed by FileRecovering, with what it replaced,
// psi.Parse (for the syntax errors) followed by syntax.ParseAll. The
// files are those under testdata/errors that kc's parser rejects.
func BenchmarkRecovery(b *testing.B) {
	paths, _ := filepath.Glob("../../testdata/errors/*.kt")
	var files []benchFile
	var size int64
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}
		if _, errs := syntax.Parse(path, string(data)); len(errs) > 0 {
			files = append(files, benchFile{path, string(data)})
			size += int64(len(data))
		}
	}
	if len(files) == 0 {
		b.Fatal("no files with syntax errors under testdata/errors")
	}
	b.Logf("%d files, %d bytes", len(files), size)
	run := func(name string, parse func(benchFile)) {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(size)
			b.ReportAllocs()
			for b.Loop() {
				for _, f := range files {
					parse(f)
				}
			}
		})
	}
	run("psi+parseall", func(f benchFile) {
		psi.Parse(f.path, f.src)
		syntax.ParseAll(f.path, f.src)
	})
	run("psi+recovering", func(f benchFile) { FileRecovering(psi.Parse(f.path, f.src)) })
}

// BenchmarkBottomUpFloor times psi's compile parse given to a bottomUp
// that only keeps its stack (floor): what the bottom-up lowering can't go
// below; with the actions written so far, lowering on after a decline
// (bottomup); and written as events (events).
func BenchmarkBottomUpFloor(b *testing.B) {
	files, size := benchCorpus(b)
	b.SetBytes(size)
	var p psi.Parser
	var u bottomUp
	var ev psimode.Events
	var lines []int32
	run := func(name string, noop bool) {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			u.noop = noop
			n := 0
			for b.Loop() {
				n++
				u.nodes = 0
				for _, f := range files {
					lines = lineStarts(f.src, lines)
					u.reset(f.path, f.src, lines)
					func() {
						defer func() { recover() }()
						p.ParseInto(f.path, f.src, &u)
					}()
				}
			}
			if noop {
				b.ReportMetric(float64(u.nodes), "nodes")
			}
		})
	}
	run("floor", true)
	run("bottomup", false)
	b.Run("events", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			for _, f := range files {
				p.ParseEvents(f.path, f.src, &ev)
			}
		}
	})
}

package psi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/psimode"
)

// BenchmarkEngine parses the repository's testdata with a reused Parser,
// eagerly, lazily (as Parse does) and in compile mode (as kc's compiler
// parses), and reports the time of psi's stages per pass over the corpus.
func BenchmarkEngine(b *testing.B) {
	type file struct{ path, src string }
	var files []file
	var size int64
	// $KC_BENCH_CORPUS, as for internal/lower's benchmarks, lists other
	// directories to parse.
	roots := filepath.SplitList(os.Getenv("KC_BENCH_CORPUS"))
	if len(roots) == 0 {
		roots = []string{"../testdata"}
	}
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".kt") {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files = append(files, file{path, string(data)})
			size += int64(len(data))
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	for _, mode := range []parseMode{modeEager, modeLazy, modeCompile} {
		name := [...]string{modeLazy: "lazy", modeEager: "eager", modeCompile: "compile"}[mode]
		b.Run(name, func(b *testing.B) {
			b.SetBytes(size)
			b.ReportAllocs()
			var p Parser
			var st ParseStages
			n := 0
			for b.Loop() {
				n++
				for _, f := range files {
					_, fst := p.parseMode(f.path, f.src, mode)
					st.Lex += fst.Lex
					st.Events += fst.Events
					st.Publish += fst.Publish
					st.Positions += fst.Positions
				}
			}
			ms := func(d time.Duration) float64 { return float64(d) / float64(n) / float64(time.Millisecond) }
			b.ReportMetric(ms(st.Lex), "lex-ms/op")
			b.ReportMetric(ms(st.Events), "events-ms/op")
			b.ReportMetric(ms(st.Publish), "publish-ms/op")
			b.ReportMetric(ms(st.Positions), "positions-ms/op")
		})
	}
	// events is compile mode written as events (ParseEvents), for
	// lowering without a tree; publish is writing the events.
	b.Run("events", func(b *testing.B) {
		b.SetBytes(size)
		b.ReportAllocs()
		var p Parser
		var ev psimode.Events
		var st ParseStages
		n := 0
		for b.Loop() {
			n++
			for _, f := range files {
				fst := p.ParseEvents(f.path, f.src, &ev)
				st.Lex += fst.Lex
				st.Events += fst.Events
				st.Publish += fst.Publish
			}
		}
		ms := func(d time.Duration) float64 { return float64(d) / float64(n) / float64(time.Millisecond) }
		b.ReportMetric(ms(st.Lex), "lex-ms/op")
		b.ReportMetric(ms(st.Events), "events-ms/op")
		b.ReportMetric(ms(st.Publish), "publish-ms/op")
	})
}

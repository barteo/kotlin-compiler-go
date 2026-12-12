package psi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// BenchmarkEngine parses the repository's testdata with a reused Parser,
// eagerly (as a compiler parses) and lazily (as Parse does), and reports
// the time of psi's stages per pass over the corpus.
func BenchmarkEngine(b *testing.B) {
	type file struct{ path, src string }
	var files []file
	var size int64
	err := filepath.WalkDir("../testdata", func(path string, d os.DirEntry, err error) error {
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
	for _, eager := range []bool{true, false} {
		name := "lazy"
		if eager {
			name = "eager"
		}
		b.Run(name, func(b *testing.B) {
			b.SetBytes(size)
			b.ReportAllocs()
			var p Parser
			var st ParseStages
			n := 0
			for b.Loop() {
				n++
				for _, f := range files {
					_, fst := p.parse(f.path, f.src, eager)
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
		})
	}
}

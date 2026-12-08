package ka

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// TestDumpFacts writes the facts, symbols and diagnostics of a facts
// session's Update of bench/gen's 200 files, and of each file of
// testdata/errors, to the directory KC_FACTS_DUMP names, with snapshots
// named by path: two builds' dumps are the same if they build the same
// facts. It is skipped without KC_FACTS_DUMP.
func TestDumpFacts(t *testing.T) {
	out := os.Getenv("KC_FACTS_DUMP")
	if out == "" {
		t.Skip("KC_FACTS_DUMP is not set")
	}
	jar, err := classpath.FindStdlib()
	if err != nil {
		t.Skipf("no kotlin-stdlib.jar (set KOTLIN_HOME): %v", err)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := Config{ModuleName: "main", Jobs: runtime.NumCPU(), ClassPath: []string{jar}}
	ctx := context.Background()
	update := func(w *bufio.Writer, name string, sources []Source) {
		s := OpenFacts(cfg)
		defer s.Close()
		m, err := s.Update(ctx, sources)
		fmt.Fprintf(w, "== %s\n", name)
		if err != nil {
			fmt.Fprintf(w, "error: %v\n", err)
			return
		}
		defer m.Close()
		dumpFactsOf(t, w, m)
	}
	file := func(name string) (*bufio.Writer, func()) {
		f, err := os.Create(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		w := bufio.NewWriter(f)
		return w, func() { w.Flush(); f.Close() }
	}
	w, done := file("ka-gen.json")
	update(w, "gen", genSources(t, 200))
	done()
	w, done = file("ka-errors.json")
	paths, _ := filepath.Glob(filepath.Join("..", "..", "testdata", "errors", "*.kt"))
	for _, p := range paths {
		abs, _ := filepath.Abs(p)
		update(w, p, []Source{{Path: abs}})
	}
	done()
}

var snapshotField = regexp.MustCompile(`"snapshot":(\d+)`)

func dumpFactsOf(t *testing.T, w *bufio.Writer, m *Model) {
	names := map[string]string{}
	for _, f := range m.Files {
		names[strconv.FormatUint(uint64(f.Snapshot.ID()), 10)] = strconv.Quote(filepath.Base(f.Path))
		fmt.Fprintf(w, "file %s %v\n", filepath.Base(f.Path), f.Facts)
	}
	line := func(v any) {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		s := snapshotField.ReplaceAllStringFunc(string(data), func(m string) string {
			if n, ok := names[strings.TrimPrefix(m, `"snapshot":`)]; ok {
				return `"snapshot":` + n
			}
			return m
		})
		w.WriteString(s)
		w.WriteByte('\n')
	}
	for _, d := range m.Diagnostics {
		line(d)
	}
	if m.Facts == nil {
		return
	}
	data := m.Facts.Data()
	for _, x := range data.Facts {
		line(x)
	}
	for _, x := range data.Symbols {
		line(x)
	}
}

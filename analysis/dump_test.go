package analysis

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// TestDumpFacts writes the facts, symbols and diagnostics of bench/gen's
// 200 files, of a Session's incremental update after an edit of them, and
// of each file of testdata/run and testdata/errors, to the directory
// KC_FACTS_DUMP names, with snapshots named by path: two builds' dumps
// are the same if they build the same facts. It is skipped without
// KC_FACTS_DUMP.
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
	lib, err := OpenLibrary(Config{ModuleName: "main", Jobs: runtime.NumCPU(), ClassPath: []string{jar}})
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	ctx := context.Background()

	snaps := genSnapshots(t, 200)
	r, err := lib.Analyze(ctx, snaps, Options{})
	if err != nil {
		t.Fatal(err)
	}
	writeDump(t, filepath.Join(out, "gen.json"), []dumped{{"gen", snaps, r}})

	// A session's incremental updates: a body edit, then a declaration's.
	s := lib.Session()
	if _, err := s.Update(ctx, snaps, Options{}); err != nil {
		t.Fatal(err)
	}
	var ds []dumped
	for k, edit := range []string{"\nfun kcEditBody(): Int { return 1 }\n", "\nclass KcEdit { val x = 1 }\n"} {
		edited := slices.Clone(snaps)
		i := (k + 1) * 7 % len(edited)
		edited[i] = psi.Parse(edited[i].Path(), edited[i].Source()+edit)
		r, err := s.Update(ctx, edited, Options{})
		if err != nil {
			t.Fatal(err)
		}
		ds = append(ds, dumped{"edit" + strconv.Itoa(k), edited, r})
		snaps = edited
	}
	writeDump(t, filepath.Join(out, "session.json"), ds)

	for _, dir := range []string{"run", "errors"} {
		paths, _ := filepath.Glob(filepath.Join("..", "testdata", dir, "*.kt"))
		ds = nil
		for _, p := range paths {
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			snap := psi.Parse(filepath.Base(p), string(data))
			r, err := lib.Analyze(ctx, []*psi.Snapshot{snap}, Options{})
			if err != nil {
				ds = append(ds, dumped{p + ": " + err.Error(), nil, nil})
				continue
			}
			ds = append(ds, dumped{p, []*psi.Snapshot{snap}, r})
		}
		writeDump(t, filepath.Join(out, dir+".json"), ds)
	}
}

type dumped struct {
	name  string
	snaps []*psi.Snapshot
	res   *Result
}

var snapshotField = regexp.MustCompile(`"snapshot":(\d+)`)

// writeDump writes each Result's Data and diagnostics, a line a fact or
// symbol, with snapshot IDs replaced by paths.
func writeDump(t *testing.T, path string, ds []dumped) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()
	for _, d := range ds {
		fmt.Fprintf(w, "== %s\n", d.name)
		if d.res == nil {
			continue
		}
		names := map[string]string{}
		for _, s := range d.snaps {
			names[strconv.FormatUint(uint64(s.ID()), 10)] = strconv.Quote(s.Path())
		}
		line := func(v any) {
			data, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			s := snapshotField.ReplaceAllStringFunc(string(data), func(m string) string {
				id := strings.TrimPrefix(m, `"snapshot":`)
				if n, ok := names[id]; ok {
					return `"snapshot":` + n
				}
				return m
			})
			w.WriteString(s)
			w.WriteByte('\n')
		}
		data := d.res.Data()
		for _, x := range d.res.Diagnostics() {
			line(x)
		}
		for _, x := range data.Facts {
			line(x)
		}
		for _, x := range data.Symbols {
			line(x)
		}
	}
}

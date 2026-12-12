package psi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEagerLazySame checks that parsing blocks and lambdas where they
// occur, as a compiler can, gives the tree that collapsing them and
// reparsing them when the tree is built gives, for every file of the
// repository's testdata without syntax errors. The compile-mode parser
// relies on it.
func TestEagerLazySame(t *testing.T) {
	var files []string
	err := filepath.WalkDir("../testdata", func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && (strings.HasSuffix(path, ".kt") || strings.HasSuffix(path, ".kts")) {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no test files")
	}
	var lazyP, eagerP Parser
	checked := 0
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		lazy, _ := lazyP.parse(path, src, false)
		if len(lazy.Diagnostics()) > 0 {
			continue
		}
		eager, _ := eagerP.parse(path, src, true)
		checked++
		if d := eager.Diagnostics(); len(d) > 0 {
			t.Errorf("%s: eager parse reports %v", path, d[0])
			continue
		}
		if lazy.NodeCount() != eager.NodeCount() {
			t.Errorf("%s: %d nodes lazily, %d eagerly", path, lazy.NodeCount(), eager.NodeCount())
			continue
		}
		for id := NodeID(1); int(id) <= lazy.NodeCount(); id++ {
			l, e := lazy.Node(id), eager.Node(id)
			if l.NumericKind() != e.NumericKind() || l.Range() != e.Range() {
				t.Errorf("%s: node %d is %s %v lazily, %s %v eagerly", path, id, l.Kind(), l.Range(), e.Kind(), e.Range())
				break
			}
		}
	}
	if checked == 0 {
		t.Fatal("no file without syntax errors")
	}
}

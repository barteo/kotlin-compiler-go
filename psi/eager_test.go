package psi

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

// TestCompileTree checks that a compile-mode tree is the eager tree
// without its whitespace and comment leaves: the same nodes, kinds,
// ranges and parents, for every file of the repository's testdata and
// psi's test sources.
func TestCompileTree(t *testing.T) {
	var files []string
	for _, root := range []string{"../testdata", "testdata/src"} {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && (strings.HasSuffix(path, ".kt") || strings.HasSuffix(path, ".kts")) {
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
	var eagerP, compileP Parser
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		eager, _ := eagerP.parse(path, src, true)
		compile, _ := compileP.parseMode(path, src, modeCompile)
		if err := sameWithoutTrivia(eager, compile); err != "" {
			t.Errorf("%s: %s", path, err)
		}
	}
}

// sameWithoutTrivia compares full with compile, a compile-mode tree of
// the same source, and describes the first difference, or returns "".
func sameWithoutTrivia(full, compile *Snapshot) string {
	// ids maps full's non-trivia nodes to compile's IDs, in preorder.
	ids := make([]NodeID, full.NodeCount()+1)
	next := NodeID(1)
	for id := NodeID(1); int(id) <= full.NodeCount(); id++ {
		f := full.Node(id)
		if f.IsLeaf() && f.IsTrivia() {
			continue
		}
		if int(next) > compile.NodeCount() {
			return fmt.Sprintf("compile tree ends before node %d, %s %v", id, f.Kind(), f.Range())
		}
		c := compile.Node(next)
		if c.NumericKind() != f.NumericKind() || c.Range() != f.Range() || c.IsLeaf() != f.IsLeaf() || c.Parent().ID() != ids[f.Parent().ID()] {
			return fmt.Sprintf("node %d is %s %v under %d, compile node %d is %s %v under %d",
				id, f.Kind(), f.Range(), ids[f.Parent().ID()], next, c.Kind(), c.Range(), c.Parent().ID())
		}
		ids[id] = next
		next++
	}
	if int(next) != compile.NodeCount()+1 {
		return fmt.Sprintf("compile tree has %d nodes, want %d", compile.NodeCount(), next-1)
	}
	if !slices.Equal(full.Diagnostics(), compile.Diagnostics()) {
		return "diagnostics differ"
	}
	return ""
}

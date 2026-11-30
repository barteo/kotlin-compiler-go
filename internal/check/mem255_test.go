package check

// A harness that measures the heap a module's checker state retains:
// what a Session would keep alive to reuse declarations (issue #255).
// It is skipped unless BENCH255_DIR is set.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/lower"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

func heap() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

func mb(b uint64) string { return fmt.Sprintf("%7.1f MB (%d)", float64(b)/(1<<20), b) }

func TestMem255(t *testing.T) {
	dir := os.Getenv("BENCH255_DIR")
	if dir == "" {
		t.Skip("BENCH255_DIR not set")
	}
	jar, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	jdk, _ := classpath.FindJDK()
	cp, err := classpath.Open(jdk, []string{jar})
	if err != nil {
		t.Fatal(err)
	}
	lib := NewLibrary(cp)
	ents, _ := filepath.Glob(filepath.Join(dir, "*.kt"))
	sort.Strings(ents)
	var snaps []*psi.Snapshot
	for _, p := range ents {
		b, _ := os.ReadFile(p)
		snaps = append(snaps, psi.Parse(p, string(b)))
	}
	lowerAll := func(sig bool) []*syntax.File {
		files := make([]*syntax.File, len(snaps))
		for i, s := range snaps {
			if sig {
				files[i], _, _ = lower.Signatures(s)
			} else {
				files[i], _, _ = lower.FileRecovering(s)
			}
		}
		return files
	}
	ctx := context.Background()
	// Warm the library's class table, which the Library keeps anyway.
	if _, err := CheckOptions(ctx, lowerAll(false), lib, 4, nil, Options{}); err != nil {
		t.Fatal(err)
	}
	fmt.Printf("module: %d files\n", len(snaps))

	for range 2 {
		x := lowerAll(true)
		h := heap()
		runtime.KeepAlive(x)
		x = nil
		fmt.Println("probe", mb(h-heap()))
	}
	total := func() uint64 { var m runtime.MemStats; runtime.ReadMemStats(&m); return m.TotalAlloc }
	{
		a0 := total()
		x := lowerAll(true)
		a1 := total()
		_, _, err := signatures(ctx, x, lib, nil, Options{Only: map[*syntax.File]bool{}})
		if err != nil {
			t.Fatal(err)
		}
		a2 := total()
		fmt.Printf("%-66s %s\n", "allocated: signature-only lowering of all files", mb(a1-a0))
		fmt.Printf("%-66s %s\n", "allocated: check.signatures over all files", mb(a2-a1))
	}
	h0 := heap()
	sigFiles := lowerAll(true)
	h1 := heap()
	u, checkers, err := signatures(ctx, sigFiles, lib, nil, Options{Only: map[*syntax.File]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	h2 := heap()
	fmt.Printf("%-66s %s\n", "signature-only syntax trees of all files", mb(h1-h0))
	fmt.Printf("%-66s %s\n", "declared universe + checkers over them (operators inferred)", mb(h2-h1))
	runtime.KeepAlive(u)
	runtime.KeepAlive(checkers)
	runtime.KeepAlive(sigFiles)
	u, checkers, sigFiles = nil, nil, nil

	h3 := heap()
	fullFiles := lowerAll(false)
	h4 := heap()
	u, checkers, err = signatures(ctx, fullFiles, lib, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	h5 := heap()
	for _, c := range checkers {
		c.checkBodies()
	}
	h6 := heap()
	fmt.Printf("%-66s %s\n", "full syntax trees of all files", mb(h4-h3))
	fmt.Printf("%-66s %s\n", "universe + checkers, every omitted type inferred", mb(h5-h4))
	fmt.Printf("%-66s %s\n", "  + after checking every body", mb(h6-h4))
	runtime.KeepAlive(u)
	runtime.KeepAlive(checkers)
	runtime.KeepAlive(fullFiles)
}

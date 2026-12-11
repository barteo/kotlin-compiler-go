package names

import (
	"fmt"
	"sync"
	"testing"
)

func TestOf(t *testing.T) {
	a, b := Of("alpha"), Of("beta")
	if a == 0 || b == 0 || a == b {
		t.Fatalf("Of gave %d and %d", a, b)
	}
	if Of("alpha") != a || Of("al"+"pha"[:3]) != a {
		t.Error("a spelling has two names")
	}
	if a.String() != "alpha" || b.String() != "beta" || Name(0).String() != "" {
		t.Errorf("String gave %q, %q and %q", a, b, Name(0))
	}
	if Find("alpha") != a || Find("a spelling nothing interned") != 0 {
		t.Error("Find is wrong")
	}
	if Of("") == 0 || Of("").String() != "" {
		t.Error("the empty spelling has no name")
	}
}

// TestConcurrent interns the same spellings from several goroutines,
// enough of them to grow the table many times.
func TestConcurrent(t *testing.T) {
	const n, workers = 20000, 8
	got := make([][]Name, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			got[w] = make([]Name, n)
			for i := range n {
				j := (i*7919 + w*31) % n // each in its own order
				got[w][j] = Of(fmt.Sprintf("concurrent%d", j))
			}
		})
	}
	wg.Wait()
	seen := map[Name]bool{}
	for i := range n {
		id := got[0][i]
		if seen[id] {
			t.Fatalf("name %d is given to two spellings", id)
		}
		seen[id] = true
		if s := fmt.Sprintf("concurrent%d", i); id.String() != s || Find(s) != id {
			t.Fatalf("name %d of %q is %q", id, s, id)
		}
		for w := 1; w < workers; w++ {
			if got[w][i] != id {
				t.Fatalf("spelling %d has names %d and %d", i, id, got[w][i])
			}
		}
	}
}

func BenchmarkOf(b *testing.B) {
	words := make([]string, 4096)
	for i := range words {
		words[i] = fmt.Sprintf("identifier%d", i)
		Of(words[i])
	}
	for i := 0; b.Loop(); i++ {
		Of(words[i&4095])
	}
}

func BenchmarkMap(b *testing.B) {
	words := make([]string, 4096)
	m := map[string]int{}
	for i := range words {
		words[i] = fmt.Sprintf("identifier%d", i)
		m[words[i]] = i
	}
	for i := 0; b.Loop(); i++ {
		_ = m[words[i&4095]]
	}
}

func BenchmarkNameMap(b *testing.B) {
	ids := make([]Name, 4096)
	m := map[Name]int{}
	for i := range ids {
		ids[i] = Of(fmt.Sprintf("identifier%d", i))
		m[ids[i]] = i
	}
	for i := 0; b.Loop(); i++ {
		_ = m[ids[i&4095]]
	}
}

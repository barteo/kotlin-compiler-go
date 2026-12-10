package cmap

import (
	"sync"
	"testing"
)

func TestMap(t *testing.T) {
	var m Map[string, int]
	if _, ok := m.Load("a"); ok {
		t.Fatal("empty map has a")
	}
	if v, loaded := m.LoadOrStore("a", 1); loaded || v != 1 {
		t.Fatalf("LoadOrStore(a, 1) = %d, %v; want 1, false", v, loaded)
	}
	if v, loaded := m.LoadOrStore("a", 2); !loaded || v != 1 {
		t.Fatalf("LoadOrStore(a, 2) = %d, %v; want 1, true", v, loaded)
	}
	m.Store("a", 3)
	if v, ok := m.Load("a"); !ok || v != 3 {
		t.Fatalf("Load(a) = %d, %v; want 3, true", v, ok)
	}
	if m.Len() != 1 {
		t.Fatalf("Len() = %d; want 1", m.Len())
	}
}

// TestConcurrent stores the same keys from many goroutines: each key
// keeps the first value stored, which every goroutine sees.
func TestConcurrent(t *testing.T) {
	var m Map[int, int]
	var wg sync.WaitGroup
	got := make([][]int, 8)
	for g := range 8 {
		wg.Go(func() {
			for k := range 1000 {
				v, _ := m.LoadOrStore(k, g)
				got[g] = append(got[g], v)
			}
		})
	}
	wg.Wait()
	for k := range 1000 {
		want, _ := m.Load(k)
		for g := range 8 {
			if got[g][k] != want {
				t.Fatalf("goroutine %d saw %d for key %d; the map holds %d", g, got[g][k], k, want)
			}
		}
	}
}

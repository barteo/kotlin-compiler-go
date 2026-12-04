package ka

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// BenchmarkPeakHeap reports the peak live heap of a facts session's
// Update of bench/gen's 200 files, with the JDK and the standard library:
// a goroutine collects garbage every 100ms and keeps the largest heap it
// finds (peak-MB), and what the Model keeps after the Update (retained-MB).
// With KC_PEAK_PROFILE set, it writes the heap profile at the peak there.
func BenchmarkPeakHeap(b *testing.B) {
	jar, err := classpath.FindStdlib()
	if err != nil {
		b.Skipf("no kotlin-stdlib.jar (set KOTLIN_HOME): %v", err)
	}
	if _, err := classpath.FindJDK(); err != nil {
		b.Skipf("no JDK (set JAVA_HOME): %v", err)
	}
	sources := genSources(b, 200)
	cfg := Config{ModuleName: "main", Jobs: runtime.NumCPU(), ClassPath: []string{jar}}
	update := func() *Model {
		s := OpenFacts(cfg)
		m, err := s.Update(context.Background(), sources)
		if err != nil {
			b.Fatal(err)
		}
		if m.Facts == nil {
			b.Fatal("no facts")
		}
		s.Close()
		return m
	}
	update().Close() // the class path's caches
	var m *Model
	peak := PeakHeap(os.Getenv("KC_PEAK_PROFILE"), func() { m = update() })
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	retained := ms.HeapAlloc
	m.Close()
	m = nil
	b.ReportAllocs()
	for b.Loop() {
		update().Close()
	}
	b.ReportMetric(float64(peak)/(1<<20), "peak-MB")
	b.ReportMetric(float64(retained)/(1<<20), "retained-MB")
}

// genSources writes bench/gen's n files and returns them as sources.
func genSources(b testing.TB, n int) []Source {
	dir := b.TempDir()
	gen, err := filepath.Abs("../../bench/gen")
	if err != nil {
		b.Fatal(err)
	}
	cmd := exec.Command("go", "run", gen, "-n", strconv.Itoa(n), "-o", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		b.Fatalf("bench/gen: %v\n%s", err, out)
	}
	var sources []Source
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".kt") {
			sources = append(sources, Source{Path: path})
		}
		return err
	})
	return sources
}

// PeakHeap runs fn and returns the largest live heap a goroutine that
// collects garbage every 100ms found while it ran. If profile isn't
// empty, the heap profile at that peak is written there.
func PeakHeap(profile string, fn func()) uint64 {
	stop, done := make(chan struct{}), make(chan uint64)
	go func() {
		var peak uint64
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				done <- peak
				return
			case <-tick.C:
				runtime.GC()
				var ms runtime.MemStats
				runtime.ReadMemStats(&ms)
				if ms.HeapAlloc > peak {
					peak = ms.HeapAlloc
					if profile != "" {
						if f, err := os.Create(profile); err == nil {
							pprof.Lookup("heap").WriteTo(f, 0)
							f.Close()
						}
					}
				}
			}
		}
	}()
	fn()
	close(stop)
	return <-done
}

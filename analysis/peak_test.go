package analysis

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
	"github.com/barteo/kotlin-compiler-go/psi"
)

// BenchmarkSessionPeakHeap reports the peak live heap of a Session's
// first Update of bench/gen's 200 files, with the JDK and the standard
// library (peak-MB: see peakHeap), and what the Result keeps after it
// (retained-MB). With KC_PEAK_PROFILE set, it writes the heap profile at
// the peak there.
func BenchmarkSessionPeakHeap(b *testing.B) {
	jar, err := classpath.FindStdlib()
	if err != nil {
		b.Skipf("no kotlin-stdlib.jar (set KOTLIN_HOME): %v", err)
	}
	if _, err := classpath.FindJDK(); err != nil {
		b.Skipf("no JDK (set JAVA_HOME): %v", err)
	}
	snaps := genSnapshots(b, 200)
	lib, err := OpenLibrary(Config{ModuleName: "main", Jobs: runtime.NumCPU(), ClassPath: []string{jar}})
	if err != nil {
		b.Fatal(err)
	}
	defer lib.Close()
	update := func() *Result {
		r, err := lib.Session().Update(context.Background(), snaps, Options{})
		if err != nil {
			b.Fatal(err)
		}
		if d := r.Diagnostics(); len(d) > 0 {
			b.Fatalf("diagnostics: %v", d[0])
		}
		return r
	}
	update() // the class path's caches
	var r *Result
	peak := peakHeap(os.Getenv("KC_PEAK_PROFILE"), func() { r = update() })
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	retained := ms.HeapAlloc
	runtime.KeepAlive(r)
	r = nil
	b.ReportAllocs()
	for b.Loop() {
		update()
	}
	b.ReportMetric(float64(peak)/(1<<20), "peak-MB")
	b.ReportMetric(float64(retained)/(1<<20), "retained-MB")
}

// genSnapshots parses bench/gen's n files.
func genSnapshots(t testing.TB, n int) []*psi.Snapshot {
	dir := t.TempDir()
	gen, err := filepath.Abs("../bench/gen")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "run", gen, "-n", strconv.Itoa(n), "-o", dir).CombinedOutput(); err != nil {
		t.Fatalf("bench/gen: %v\n%s", err, out)
	}
	var snaps []*psi.Snapshot
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".kt") {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(dir, path)
			snaps = append(snaps, psi.Parse(rel, string(data)))
		}
		return err
	})
	return snaps
}

// peakHeap runs fn and returns the largest live heap a goroutine that
// collects garbage every 100ms found while it ran. If profile isn't
// empty, the heap profile at that peak is written there.
func peakHeap(profile string, fn func()) uint64 {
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

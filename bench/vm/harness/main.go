// Command harness measures kc run in-process: it compiles a Kotlin
// program in memory against kc's runtime library, as kc run does, then
// runs its main in kc's VM, and reports the time of each phase, the VM's
// counters and the Go heap's statistics, on one line of key=value pairs
// on stderr. The program's own output goes to stdout.
//
//	go build -tags vmstats -o bin/vmharness ./bench/vm/harness
//	bin/vmharness [-cp path] [-no-stdlib] [-runs N] [-cpuprofile f] [-memprofile f] file.kt [-- args...]
//
// Built with -tags vmstats, the VM counts the bytecodes it executes, the
// calls it makes and the classes it defines, and the line has
// ops, calls, classes and their times; the counting costs time, so time
// throughput with a harness built without the tag.
//
// Phases:
//
//	krt_ms      building the runtime library's class files (krt.Classes, once per process)
//	compile_ms  driver.CompileMem, after krt
//	vmnew_ms    vm.New
//	run_ms      vm.RunMain: class loading, code decoding and execution
//	class_ms    of run_ms, defining classes (vmstats)
//	decode_ms   of run_ms, decoding code and finding natives (vmstats)
//	run2_ms     with -runs > 1, the fastest later run, each in a new VM
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"runtime/pprof"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/driver"
	"github.com/barteo/kotlin-compiler-go/internal/krt"
	"github.com/barteo/kotlin-compiler-go/internal/vm"
)

func main() {
	cp := flag.String("cp", "", "class path; the Kotlin stdlib is added unless -no-stdlib")
	noStdlib := flag.Bool("no-stdlib", false, "don't add the Kotlin standard library")
	mainClass := flag.String("main", "", "the class whose main to run (default: the first with one)")
	runs := flag.Int("runs", 1, "run main this many times, each in a new VM")
	cpuprofile := flag.String("cpuprofile", "", "write a CPU profile of the runs to this file")
	memprofile := flag.String("memprofile", "", "write a heap (allocation) profile after the runs to this file")
	quiet := flag.Bool("q", false, "discard the program's stdout")
	jobs := flag.Int("j", runtime.NumCPU(), "compile workers")
	flag.Parse()
	args := flag.Args()
	var progArgs []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, progArgs = args[:i], args[i+1:]
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: harness [flags] file.kt... [-- args...]")
		os.Exit(2)
	}
	var stdout io.Writer = os.Stdout
	if *quiet {
		stdout = io.Discard
	}
	res := map[string]string{}
	keys := []string{}
	put := func(k, format string, v ...any) {
		if _, ok := res[k]; !ok {
			keys = append(keys, k)
		}
		res[k] = fmt.Sprintf(format, v...)
	}
	ms := func(d time.Duration) float64 { return float64(d) / 1e6 }
	put("file", "%s", filepath.Base(args[0]))

	start := time.Now()
	if _, err := krt.Classes(); err != nil {
		fatal(err)
	}
	put("krt_ms", "%.1f", ms(time.Since(start)))

	opts := driver.Options{Runtime: true, Jobs: *jobs, ModuleName: "main", NoWarn: true, JavaTypes: true}
	if *cp != "" {
		opts.ClassPath = filepath.SplitList(*cp)
	}
	if !*noStdlib && !slices.ContainsFunc(opts.ClassPath, func(e string) bool { return strings.HasPrefix(filepath.Base(e), "kotlin-stdlib") }) {
		lib, err := classpath.FindStdlib()
		if err != nil {
			fatal(fmt.Errorf("no Kotlin stdlib (set KOTLIN_HOME, or pass -cp or -no-stdlib): %w", err))
		}
		opts.ClassPath = append(opts.ClassPath, lib)
	}
	t := time.Now()
	prog, _, err := driver.CompileMem(args, opts)
	if err != nil {
		fatal(err)
	}
	defer prog.ClassPath.Close()
	put("compile_ms", "%.1f", ms(time.Since(t)))
	class := strings.ReplaceAll(*mainClass, ".", "/")
	if class == "" {
		mains := vm.Mains(prog.Classes)
		if len(mains) == 0 {
			fatal(fmt.Errorf("no main"))
		}
		class = mains[0]
	}

	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		if err != nil {
			fatal(err)
		}
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	runtime.GC()
	before := readMetrics()
	sampler := startSampler()
	var best time.Duration
	for i := 0; i < *runs; i++ {
		t = time.Now()
		m, err := vm.New(vm.Config{Classes: prog.Classes, ClassPath: prog.ClassPath, Stdout: stdout, Stderr: os.Stderr})
		if err != nil {
			fatal(err)
		}
		vmNew := time.Since(t)
		t = time.Now()
		code := m.RunMain(class, progArgs)
		run := time.Since(t)
		if code != 0 {
			fmt.Fprintf(os.Stderr, "harness: exit code %d\n", code)
		}
		if i == 0 {
			put("vmnew_ms", "%.2f", ms(vmNew))
			put("run_ms", "%.1f", ms(run))
			if s := m.Stats(); s.StatsCompiled {
				put("ops", "%d", s.Ops)
				put("calls", "%d", s.Calls)
				put("native_calls", "%d", s.NativeCalls)
				put("classes", "%d", s.Classes)
				put("class_ms", "%.1f", ms(s.ClassTime))
				put("decoded", "%d", s.Decoded)
				put("decode_ms", "%.1f", ms(s.DecodeTime))
				put("mops_per_s", "%.1f", float64(s.Ops)/run.Seconds()/1e6)
			}
		} else if best == 0 || run < best {
			best = run
		}
	}
	peakHeap, peakTotal := sampler()
	after := readMetrics()
	if best > 0 {
		put("run2_ms", "%.1f", ms(best))
	}
	put("total_ms", "%.1f", ms(time.Since(start)))
	d := func(k string) float64 { return after[k] - before[k] }
	put("alloc_mb", "%.1f", d("/gc/heap/allocs:bytes")/(1<<20))
	put("alloc_objs", "%.0f", d("/gc/heap/allocs:objects"))
	put("gc_cycles", "%.0f", d("/gc/cycles/total:gc-cycles"))
	if cpu := d("/cpu/classes/total:cpu-seconds") - d("/cpu/classes/idle:cpu-seconds"); cpu > 0 {
		put("gc_cpu_pct", "%.1f", 100*d("/cpu/classes/gc/total:cpu-seconds")/cpu)
	}
	put("peak_heap_mb", "%.1f", peakHeap/(1<<20))
	put("peak_go_mem_mb", "%.1f", peakTotal/(1<<20))
	var ru syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	put("maxrss_mb", "%.1f", float64(ru.Maxrss)/1024)
	put("cpu_ms", "%.1f", ms(time.Duration(ru.Utime.Nano()+ru.Stime.Nano())))

	if *memprofile != "" {
		f, err := os.Create(*memprofile)
		if err != nil {
			fatal(err)
		}
		pprof.Lookup("allocs").WriteTo(f, 0)
		f.Close()
	}
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(k + "=" + res[k])
	}
	fmt.Fprintln(os.Stderr, b.String())
}

var metricNames = []string{
	"/gc/heap/allocs:bytes", "/gc/heap/allocs:objects", "/gc/cycles/total:gc-cycles",
	"/cpu/classes/total:cpu-seconds", "/cpu/classes/idle:cpu-seconds", "/cpu/classes/gc/total:cpu-seconds",
	"/memory/classes/heap/objects:bytes", "/memory/classes/total:bytes",
}

func readMetrics() map[string]float64 {
	samples := make([]metrics.Sample, len(metricNames))
	for i, n := range metricNames {
		samples[i].Name = n
	}
	metrics.Read(samples)
	out := map[string]float64{}
	for _, s := range samples {
		switch s.Value.Kind() {
		case metrics.KindUint64:
			out[s.Name] = float64(s.Value.Uint64())
		case metrics.KindFloat64:
			out[s.Name] = s.Value.Float64()
		}
	}
	return out
}

// startSampler samples the live heap and the Go runtime's memory every
// 5ms; the function it returns stops it and returns the peaks.
func startSampler() func() (heap, total float64) {
	var mu sync.Mutex
	var heap, total float64
	stop := make(chan struct{})
	done := make(chan struct{})
	sample := func() {
		m := readMetrics()
		mu.Lock()
		heap = max(heap, m["/memory/classes/heap/objects:bytes"])
		total = max(total, m["/memory/classes/total:bytes"])
		mu.Unlock()
	}
	go func() {
		defer close(done)
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				sample()
			}
		}
	}()
	return func() (float64, float64) {
		sample()
		close(stop)
		<-done
		mu.Lock()
		defer mu.Unlock()
		return heap, total
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "harness:", err)
	os.Exit(1)
}

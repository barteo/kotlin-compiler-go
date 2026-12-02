// Command vmperf benchmarks kc run, kc's own VM, against the JVM on the
// programs of bench/vm, and writes bench/results/vm-perf.md.
//
//	go run ./bench/vmperf [-runs 5] [-o bench/results/vm-perf.md]
//	go run ./bench/vmperf -check     # each program once under kc run, outputs compared
//	go run ./bench/vmperf -update    # rewrite bench/vm/*.out from the JVM
//	go run ./bench/vmperf -kc        # time kc run alone; write no report
//
// Each program times its own work with System.nanoTime and prints
// "bench-ns <n>" to stderr, so kc and the JVM are compared on the work
// alone, without compiling or starting a JVM. The harness also records
// each run's wall time and peak RSS, and takes the medians. Startup is
// measured separately, as the wall time of testdata/run/hello.kt.
//
// It runs from the repository's root. The Kotlin standard library is
// KOTLIN_HOME's or kotlinc's on PATH; kotlinx-coroutines-core-jvm.jar is
// next to it, as in kotlinc's lib/. A program's "// JARS:" line names the
// jars it needs, looked for in KC_TEST_JARS (bench/interp-jars.sh) and the
// standard library's directory; a program whose jars are missing is
// skipped. The JVM columns need java and kotlinc; without them they are
// left out.
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

const progDir = "bench/vm"

// program is a benchmark program and what it needs on its class path.
type program struct {
	name string // the file's base name, without .kt
	path string
	jars []string // libraries besides the standard library
	main string   // its facade class
	skip string   // why it can't run here, or ""
}

// sample is one run's measurements.
type sample struct {
	work time.Duration // the program's own bench-ns; 0 if it printed none
	wall time.Duration
	rss  int64 // peak RSS, in bytes
}

// result is the medians of a program's runs on one VM.
type result struct {
	work, wall time.Duration
	rss        int64
	ok         bool
}

func main() {
	runs := flag.Int("runs", 5, "runs of each program on each VM")
	check := flag.Bool("check", false, "run each program once under kc run and compare its output; write no report")
	update := flag.Bool("update", false, "rewrite the programs' .out files from the JVM's output")
	out := flag.String("o", "bench/results/vm-perf.md", "the report to write")
	only := flag.String("only", "", "run only the programs whose names start with this")
	kcOnly := flag.Bool("kc", false, "time kc run alone, without the JVM; write no report")
	flag.Parse()
	if err := run(*runs, *check, *update, *kcOnly, *out, *only); err != nil {
		fmt.Fprintln(os.Stderr, "vmperf:", err)
		os.Exit(1)
	}
}

func run(runs int, check, update, kcOnly bool, out, only string) error {
	if _, err := os.Stat(progDir); err != nil {
		return fmt.Errorf("run from the repository's root: %v", err)
	}
	tmp, err := os.MkdirTemp("", "vmperf")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	lib, err := classpath.FindStdlib()
	if err != nil {
		return err
	}
	kc := filepath.Join(tmp, "kc")
	if b, err := exec.Command("go", "build", "-o", kc, "./cmd/kc").CombinedOutput(); err != nil {
		return fmt.Errorf("go build: %v\n%s", err, b)
	}
	progs, err := programs(lib, only)
	if err != nil {
		return err
	}
	// Check mode runs kc alone: it must work where there is no JDK.
	var jvm *jvmTools
	if check {
		runs = 1
	} else if kcOnly {
		if update {
			return fmt.Errorf("-update and -kc don't go together")
		}
	} else if jvm = findJVM(lib); update && jvm == nil {
		return fmt.Errorf("-update needs java and kotlinc")
	}
	failed := false
	kcRes := map[string]result{}
	intRes := map[string]result{}
	jitRes := map[string]result{}
	for _, p := range progs {
		if p.skip != "" {
			fmt.Fprintf(os.Stderr, "%-12s skipped: %s\n", p.name, p.skip)
			continue
		}
		want, _ := os.ReadFile(strings.TrimSuffix(p.path, ".kt") + ".out")
		var jar string
		if jvm != nil {
			if jar, err = jvm.compile(p, tmp); err != nil {
				return err
			}
			if update {
				got, _, err := measure(jvm.cmd(p, jar, lib, false))
				if err != nil {
					return fmt.Errorf("%s on the JVM: %v", p.name, err)
				}
				if err := os.WriteFile(strings.TrimSuffix(p.path, ".kt")+".out", got, 0o644); err != nil {
					return err
				}
				want = got
			}
		}
		if want == nil {
			return fmt.Errorf("%s has no .out file: run with -update", p.name)
		}
		runOn := func(vm string, cmd func() *exec.Cmd) result {
			var ss []sample
			for i := 0; i < runs; i++ {
				got, s, err := measure(cmd())
				if err != nil || !bytes.Equal(got, want) {
					if err == nil {
						err = fmt.Errorf("output differs from %s.out:\n%s", p.name, got)
					}
					fmt.Fprintf(os.Stderr, "%-12s %s: FAIL: %v\n", p.name, vm, err)
					failed = true
					return result{}
				}
				ss = append(ss, s)
			}
			r := medians(ss)
			fmt.Fprintf(os.Stderr, "%-12s %-8s %8.1f ms work %8.1f ms wall %7.1f MB\n", p.name, vm, ms(r.work), ms(r.wall), mb(r.rss))
			return r
		}
		kcRes[p.name] = runOn("kc", func() *exec.Cmd { return kcCmd(kc, p, false) })
		if jvm != nil {
			intRes[p.name] = runOn("java-int", func() *exec.Cmd { return jvm.cmd(p, jar, lib, true) })
			jitRes[p.name] = runOn("java", func() *exec.Cmd { return jvm.cmd(p, jar, lib, false) })
		}
	}
	// Startup: hello, as wall time.
	hello := program{name: "hello", path: "testdata/run/hello.kt", main: "HelloKt"}
	helloWant, err := os.ReadFile("testdata/run/hello.out")
	if err != nil {
		return err
	}
	startup := func(vm string, cmd func() *exec.Cmd) result {
		var ss []sample
		for i := 0; i < max(runs, 5); i++ {
			got, s, err := measure(cmd())
			if err != nil || !bytes.Equal(got, helloWant) {
				fmt.Fprintf(os.Stderr, "hello %s: FAIL: %v %q\n", vm, err, got)
				failed = true
				return result{}
			}
			ss = append(ss, s)
		}
		r := medians(ss)
		fmt.Fprintf(os.Stderr, "%-21s %8.1f ms wall %7.1f MB\n", "hello "+vm, ms(r.wall), mb(r.rss))
		return r
	}
	type row struct {
		name string
		r    result
	}
	var starts []row
	if !check {
		starts = append(starts,
			row{"kc run -no-stdlib", startup("kc-nolib", func() *exec.Cmd { return kcCmd(kc, hello, true) })},
			row{"kc run", startup("kc", func() *exec.Cmd { return kcCmd(kc, hello, false) })})
		if jvm != nil {
			jar, err := jvm.compile(hello, tmp)
			if err != nil {
				return err
			}
			starts = append(starts, row{"java (kotlinc's jar)", startup("java", func() *exec.Cmd { return jvm.cmd(hello, jar, lib, false) })})
		}
	} else {
		startup("kc", func() *exec.Cmd { return kcCmd(kc, hello, false) })
	}
	if failed {
		return fmt.Errorf("some programs failed")
	}
	if check || kcOnly {
		return nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# kc run against the JVM\n\n")
	fmt.Fprintf(&b, "`go run ./bench/vmperf` writes this report from the programs of `bench/vm`: the median of %d runs of each. ", runs)
	b.WriteString("**Work** is the time the program measures around its own work with `System.nanoTime()`, so it leaves out compiling and starting the VM; **peak RSS** is the whole process's. `kc run` compiles in memory before it runs, so its peak RSS includes the compiler's.\n\n")
	fmt.Fprintf(&b, "- Date: %s\n", time.Now().UTC().Format("2006-01-02"))
	fmt.Fprintf(&b, "- Machine: %s, %d CPUs, %s/%s\n", cpuModel(), runtime.NumCPU(), runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "- Go: %s\n", runtime.Version())
	fmt.Fprintf(&b, "- Kotlin standard library: %s\n", jarVersion(lib))
	if jvm != nil {
		fmt.Fprintf(&b, "- Java: %s\n", jvm.version)
	} else {
		b.WriteString("- Java: not found; the JVM columns are empty\n")
	}
	b.WriteString("\n| Program | kc run | java -Xint | java | kc / -Xint | kc / java | kc peak RSS | -Xint peak RSS |\n")
	b.WriteString("|:---|---:|---:|---:|---:|---:|---:|---:|\n")
	var ratiosInt, ratiosJIT []float64
	for _, p := range progs {
		k, ok := kcRes[p.name]
		if !ok {
			fmt.Fprintf(&b, "| %s | skipped: %s | | | | | | |\n", p.name, p.skip)
			continue
		}
		i, j := intRes[p.name], jitRes[p.name]
		rInt, rJIT := ratio(k.work, i.work), ratio(k.work, j.work)
		if rInt > 0 {
			ratiosInt = append(ratiosInt, rInt)
		}
		if rJIT > 0 {
			ratiosJIT = append(ratiosJIT, rJIT)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n", p.name, msCell(k.work), msCell(i.work), msCell(j.work), ratioCell(rInt), ratioCell(rJIT), mbCell(k.rss), mbCell(i.rss))
	}
	fmt.Fprintf(&b, "| **geometric mean** | | | | **%s** | **%s** | | |\n", ratioCell(geomean(ratiosInt)), ratioCell(geomean(ratiosJIT)))
	b.WriteString("\n## Startup: `testdata/run/hello.kt`, wall time\n\n")
	b.WriteString("| Command | Wall | Peak RSS |\n|:---|---:|---:|\n")
	for _, s := range starts {
		fmt.Fprintf(&b, "| %s | %s | %s |\n", s.name, msCell(s.r.wall), mbCell(s.r.rss))
	}
	if err := os.WriteFile(out, []byte(b.String()), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "vmperf: wrote", out)
	return nil
}

// programs lists bench/vm's programs, with the jars each needs.
func programs(lib, only string) ([]program, error) {
	files, err := filepath.Glob(filepath.Join(progDir, "*.kt"))
	if err != nil {
		return nil, err
	}
	dirs := append(filepath.SplitList(os.Getenv("KC_TEST_JARS")), filepath.Dir(lib))
	var out []program
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".kt")
		if !strings.HasPrefix(name, only) {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		p := program{name: name, path: f, main: facade(name)}
		var names []string
		if rest, ok := strings.CutPrefix(string(src), "// JARS:"); ok {
			line, _, _ := strings.Cut(rest, "\n")
			names = strings.Fields(line)
		}
		if strings.Contains(string(src), "import kotlinx.coroutines.") {
			names = append(names, "kotlinx-coroutines-core-jvm.jar")
		}
		for _, n := range names {
			found := ""
			for _, d := range dirs {
				if _, err := os.Stat(filepath.Join(d, n)); err == nil {
					found = filepath.Join(d, n)
					break
				}
			}
			if found == "" {
				p.skip = n + " not found in KC_TEST_JARS"
				break
			}
			p.jars = append(p.jars, found)
		}
		out = append(out, p)
	}
	return out, nil
}

// facade is the facade class of a file name.kt with no package.
func facade(name string) string {
	return strings.ToUpper(name[:1]) + name[1:] + "Kt"
}

func kcCmd(kc string, p program, noStdlib bool) *exec.Cmd {
	args := []string{"run"}
	if noStdlib {
		args = append(args, "-no-stdlib")
	}
	if len(p.jars) > 0 {
		args = append(args, "-cp", strings.Join(p.jars, string(os.PathListSeparator)))
	}
	return exec.Command(kc, append(args, p.path)...)
}

// jvmTools are java and kotlinc.
type jvmTools struct {
	java, kotlinc, version string
}

func findJVM(lib string) *jvmTools {
	java, err := exec.LookPath("java")
	if err != nil {
		return nil
	}
	kotlinc := filepath.Join(filepath.Dir(filepath.Dir(lib)), "bin", "kotlinc")
	if _, err := os.Stat(kotlinc); err != nil {
		if kotlinc, err = exec.LookPath("kotlinc"); err != nil {
			return nil
		}
	}
	cmd := exec.Command(java, "-version")
	cmd.Env = jvmEnv()
	b, _ := cmd.CombinedOutput()
	version, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
	return &jvmTools{java: java, kotlinc: kotlinc, version: version}
}

// jvmEnv is the environment without the variables that make the JVM
// print a line on startup.
func jvmEnv() []string {
	var env []string
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "JAVA_TOOL_OPTIONS=") && !strings.HasPrefix(e, "_JAVA_OPTIONS=") {
			env = append(env, e)
		}
	}
	return env
}

// compile compiles p with kotlinc into a jar under tmp.
func (j *jvmTools) compile(p program, tmp string) (string, error) {
	jar := filepath.Join(tmp, p.name+".jar")
	args := []string{p.path, "-d", jar, "-nowarn"}
	if len(p.jars) > 0 {
		args = append(args, "-cp", strings.Join(p.jars, string(os.PathListSeparator)))
	}
	cmd := exec.Command(j.kotlinc, args...)
	cmd.Env = jvmEnv()
	if b, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("kotlinc %s: %v\n%s", p.path, err, b)
	}
	return jar, nil
}

func (j *jvmTools) cmd(p program, jar, lib string, interpreted bool) *exec.Cmd {
	cp := strings.Join(append([]string{jar, lib}, p.jars...), string(os.PathListSeparator))
	args := []string{"-cp", cp, p.main}
	if interpreted {
		args = append([]string{"-Xint"}, args...)
	}
	cmd := exec.Command(j.java, args...)
	cmd.Env = jvmEnv()
	return cmd
}

// measure runs cmd and returns its stdout and measurements.
func measure(cmd *exec.Cmd) ([]byte, sample, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	start := time.Now()
	err := cmd.Run()
	s := sample{wall: time.Since(start)}
	if err != nil {
		return stdout.Bytes(), s, fmt.Errorf("%v\n%s", err, stderr.String())
	}
	if ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok {
		s.rss = int64(ru.Maxrss)
		if runtime.GOOS != "darwin" {
			s.rss *= 1024 // KiB on Linux
		}
	}
	s.work = parseWork(stderr.Bytes())
	return stdout.Bytes(), s, nil
}

// parseWork finds the "bench-ns <n>" line of a program's stderr.
func parseWork(stderr []byte) time.Duration {
	sc := bufio.NewScanner(bytes.NewReader(stderr))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "bench-ns "); ok {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				return time.Duration(n)
			}
		}
	}
	return 0
}

func medians(ss []sample) result {
	var work, wall []time.Duration
	var rss []int64
	for _, s := range ss {
		work = append(work, s.work)
		wall = append(wall, s.wall)
		rss = append(rss, s.rss)
	}
	return result{work: median(work), wall: median(wall), rss: median(rss), ok: true}
}

func median[T int64 | time.Duration](xs []T) T {
	if len(xs) == 0 {
		return 0
	}
	ys := slices.Clone(xs)
	slices.Sort(ys)
	if len(ys)%2 == 1 {
		return ys[len(ys)/2]
	}
	return (ys[len(ys)/2-1] + ys[len(ys)/2]) / 2
}

func geomean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += math.Log(x)
	}
	return math.Exp(sum / float64(len(xs)))
}

func ratio(a, b time.Duration) float64 {
	if a <= 0 || b <= 0 {
		return 0
	}
	return float64(a) / float64(b)
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
func mb(n int64) float64         { return float64(n) / (1 << 20) }

func msCell(d time.Duration) string {
	if d <= 0 {
		return "–"
	}
	return fmt.Sprintf("%.0f ms", ms(d))
}

func mbCell(n int64) string {
	if n <= 0 {
		return "–"
	}
	return fmt.Sprintf("%.0f MB", mb(n))
}

func ratioCell(r float64) string {
	if r <= 0 {
		return "–"
	}
	return fmt.Sprintf("%.2f×", r)
}

func cpuModel() string {
	b, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return "unknown CPU"
	}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "model name" {
			return strings.TrimSpace(v)
		}
	}
	return "unknown CPU"
}

// jarVersion is a jar's Implementation-Version.
func jarVersion(path string) string {
	r, err := zip.OpenReader(path)
	if err != nil {
		return "unknown"
	}
	defer r.Close()
	f, err := r.Open("META-INF/MANIFEST.MF")
	if err != nil {
		return "unknown"
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	for _, line := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Implementation-Version:"); ok {
			return strings.TrimSpace(v)
		}
	}
	return "unknown"
}

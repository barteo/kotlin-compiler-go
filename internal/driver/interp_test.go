package driver

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/vm"
)

// interpSkip lists the testdata/run programs kc run can't run yet, one
// per line as name or name/stdlib, each with why after a '#'.
const interpSkip = "../../testdata/interp_skip.txt"

// TestInterp compiles each testdata/run program against kc's runtime
// library, with no JDK, runs it in kc's own VM, in this process, and
// compares stdout with its .out file, as TestRun does on the JVM.
//
// Programs testdata/interp_skip.txt lists may fail; the test fails if
// another one does, and reports listed ones that pass. KC_INTERP=prefix
// runs the programs whose names start with prefix, and
// KC_INTERP_UPDATE=1 rewrites the skip list from the results.
func TestInterp(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/run/*.kt")
	dirs, _ := filepath.Glob("../../testdata/run/*/main.kt")
	for _, d := range dirs {
		files = append(files, filepath.Dir(d))
	}
	filter := os.Getenv("KC_INTERP")
	update := os.Getenv("KC_INTERP_UPDATE") != ""
	skip := readSkipList(t)
	lib := stdlib()
	type result struct {
		name   string
		ok     bool
		reason string
	}
	var (
		mu      sync.Mutex
		results []result
		misses  = map[string]int{}
	)
	t.Run("programs", func(t *testing.T) {
		for _, f := range files {
			name := strings.TrimSuffix(filepath.Base(f), ".kt")
			for _, withLib := range []bool{false, true} {
				sub := name
				if withLib {
					sub += "/stdlib"
				}
				if filter != "" && !strings.HasPrefix(sub, filter) {
					continue
				}
				if withLib && lib == "" || !withLib && usesStdlib(f) {
					continue
				}
				t.Run(sub, func(t *testing.T) {
					t.Parallel()
					reason, missing := interpProgram(f, lib, withLib)
					mu.Lock()
					results = append(results, result{sub, reason == "", reason})
					for _, m := range missing {
						misses[m]++
					}
					mu.Unlock()
					_, listed := skip[sub]
					switch {
					case reason != "" && !listed && !update:
						t.Error(reason)
					case reason != "":
						t.Skip(firstLine(reason))
					case listed && !update:
						t.Logf("passes now: remove it from %s", interpSkip)
					}
				})
			}
		}
	})
	sort.Slice(results, func(i, j int) bool { return results[i].name < results[j].name })
	pass := map[bool]int{}
	total := map[bool]int{}
	for _, r := range results {
		lib := strings.HasSuffix(r.name, "/stdlib") || strings.HasPrefix(r.name, "stdlib")
		total[lib]++
		if r.ok {
			pass[lib]++
		}
	}
	t.Logf("without stdlib: %d of %d pass; with stdlib: %d of %d pass", pass[false], total[false], pass[true], total[true])
	keys := make([]string, 0, len(misses))
	for k := range misses {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if misses[keys[i]] != misses[keys[j]] {
			return misses[keys[i]] > misses[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if len(keys) > 60 {
		keys = keys[:60]
	}
	for _, k := range keys {
		t.Logf("missing in %3d programs: %s", misses[k], k)
	}
	if update && filter == "" {
		var b strings.Builder
		b.WriteString("# The testdata/run programs kc run can't run yet: see TestInterp.\n")
		for _, r := range results {
			if !r.ok {
				fmt.Fprintf(&b, "%s # %s\n", r.name, firstLine(r.reason))
			}
		}
		if err := os.WriteFile(interpSkip, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}

func readSkipList(t *testing.T) map[string]string {
	m := map[string]string{}
	f, err := os.Open(interpSkip)
	if err != nil {
		return m
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, why, _ := strings.Cut(line, "#")
		m[strings.TrimSpace(name)] = strings.TrimSpace(why)
	}
	return m
}

// interpProgram compiles and runs a test program in the VM. It returns
// why it failed, or "", and what the runtime library lacked.
func interpProgram(f, lib string, withLib bool, jars ...string) (reason string, missing []string) {
	want, err := os.ReadFile(strings.TrimSuffix(f, ".kt") + ".out")
	if err != nil {
		return "missing .out", nil
	}
	opts := Options{Jobs: runtime.NumCPU(), Runtime: true}
	if withLib {
		opts.ClassPath = []string{lib}
		// kotlin-reflect and kotlinx.coroutines, as TestRun adds them.
		if strings.HasPrefix(filepath.Base(f), "stdlibReflect") {
			opts.ClassPath = append(opts.ClassPath, filepath.Join(filepath.Dir(lib), "kotlin-reflect.jar"))
		}
		if strings.HasPrefix(filepath.Base(f), "stdlibCoroutines") {
			opts.ClassPath = append(opts.ClassPath, kotlinxCoroutines(lib))
		}
	}
	opts.ClassPath = append(opts.ClassPath, jars...)
	srcs, main := []string{f}, f
	if !strings.HasSuffix(f, ".kt") {
		var err error
		if srcs, err = ktSources(f); err != nil {
			return err.Error(), nil
		}
		main = filepath.Join(f, "main.kt")
	}
	flagOptions(&opts, kotlincFlags(main))
	prog, _, err := CompileMem(srcs, opts)
	if err != nil {
		return "compile: " + err.Error(), nil
	}
	defer prog.ClassPath.Close()
	class := facadeOf(main)
	if class == "" {
		mains := vm.Mains(prog.Classes)
		if len(mains) == 0 {
			return "no main class", nil
		}
		class = mains[0]
	}
	var stdout, stderr bytes.Buffer
	m, err := vm.New(vm.Config{Classes: prog.Classes, ClassPath: prog.ClassPath, Stdout: &stdout, Stderr: &stderr, Stdin: strings.NewReader("")})
	if err != nil {
		return "vm: " + err.Error(), nil
	}
	done := make(chan int, 1)
	var crash string
	go func() {
		defer func() {
			if r := recover(); r != nil {
				buf := make([]byte, 8<<10)
				buf = buf[:runtime.Stack(buf, false)]
				crash = fmt.Sprintf("vm panic: %v\n%s", r, buf)
				done <- -1
			}
		}()
		done <- m.RunMain(class, nil)
	}()
	timeout := 20 * time.Second
	if raceEnabled {
		timeout *= 5
	}
	var code int
	select {
	case code = <-done:
	case <-time.After(timeout):
		m.Halt(124)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		return "timed out", m.MissingList()
	}
	missing = m.MissingList()
	if crash != "" {
		return crash, missing
	}
	if code != 0 {
		// The first line names the exception, for the skip list.
		first := strings.TrimPrefix(firstLine(strings.TrimSpace(stderr.String())), `Exception in thread "main" `)
		return fmt.Sprintf("exit code %d: %s\n%s", code, first, tail(stderr.String(), 3000)), missing
	}
	if got := stdout.String(); got != string(want) {
		return "output mismatch\n" + diff(string(want), got), missing
	}
	return "", missing
}

func tail(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

func ktSources(dir string) ([]string, error) {
	var out []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(path, ".kt") {
			out = append(out, path)
		}
		return err
	})
	slices.Sort(out)
	return out, err
}

// facadeOf returns the internal name of a source file's facade class.
func facadeOf(path string) string {
	src, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	f, errs := syntax.Parse(path, string(src))
	if len(errs) > 0 {
		return ""
	}
	return f.Facade
}

// TestInterpJars runs the programs of testdata/interp_jars, which use
// Java and Kotlin libraries, in the VM: kc run with the libraries' jars
// on its class path. A program's first line names the jars it needs
// ("// JARS: a.jar b.jar"), which the test looks for in the directories
// KC_TEST_JARS lists and in the standard library's directory; it skips
// a program whose jars it doesn't find.
func TestInterpJars(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("no kotlin-stdlib")
	}
	dirs := append(filepath.SplitList(os.Getenv("KC_TEST_JARS")), filepath.Dir(lib))
	files, _ := filepath.Glob("../../testdata/interp_jars/*.kt")
	for _, f := range files {
		t.Run(strings.TrimSuffix(filepath.Base(f), ".kt"), func(t *testing.T) {
			t.Parallel()
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			names, ok := strings.CutPrefix(firstLine(string(src)), "// JARS:")
			if !ok {
				t.Fatalf("%s: no // JARS: line", f)
			}
			var jars []string
			for _, n := range strings.Fields(names) {
				found := ""
				for _, d := range dirs {
					if _, err := os.Stat(filepath.Join(d, n)); err == nil {
						found = filepath.Join(d, n)
						break
					}
				}
				if found == "" {
					t.Skipf("%s not found in KC_TEST_JARS", n)
				}
				jars = append(jars, found)
			}
			if reason, _ := interpProgram(f, lib, true, jars...); reason != "" {
				t.Error(reason)
			}
		})
	}
}

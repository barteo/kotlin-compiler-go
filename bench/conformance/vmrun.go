package main

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/krt"
	"github.com/barteo/kotlin-compiler-go/internal/vm"
)

// catMissing is the -vm mode's category of a test whose box() failed
// after asking for a class or native method kc's runtime library lacks.
const catMissing = "missing krt API"

// vmRunner runs box() in kc's interpreter, internal/vm, in this
// process, as BoxRunner does in a JVM: the -vm mode, which compiles the
// tests against kc's runtime library (kc -runtime) instead of a JDK.
type vmRunner struct {
	libs    []string // the standard library and kotlin-test
	reflect string
	timeout time.Duration
}

// vmOutcome is what running box() in the VM came to.
type vmOutcome struct {
	result  string // box()'s result
	thrown  string // the stack trace of what it threw, or System.exit
	err     string // why it didn't run, or how the VM failed
	timeout bool
	missing []string // the classes and natives the VM lacked, most asked for first
}

// run runs box() of class with the class path dirs.
func (v *vmRunner) run(class string, dirs []string, withReflect bool) vmOutcome {
	base, err := krt.Classes()
	if err != nil {
		return vmOutcome{err: err.Error()}
	}
	entries := append(dirs[:len(dirs):len(dirs)], v.libs...)
	if withReflect && v.reflect != "" {
		entries = append(entries, v.reflect)
	}
	cp, err := classpath.OpenBase(base, entries)
	if err != nil {
		return vmOutcome{err: err.Error()}
	}
	defer cp.Close()
	var out strings.Builder
	m, err := vm.New(vm.Config{ClassPath: cp, Stdout: &out, Stderr: &out, Stdin: strings.NewReader("")})
	if err != nil {
		return vmOutcome{err: "vm: " + err.Error()}
	}
	done := make(chan vmOutcome, 1)
	go func() {
		var o vmOutcome
		defer func() {
			if r := recover(); r != nil {
				buf := make([]byte, 8<<10)
				buf = buf[:runtime.Stack(buf, false)]
				o.err = fmt.Sprintf("vm panic: %v\n%s", r, buf)
			}
			done <- o
		}()
		var err error
		o.result, o.thrown, err = m.CallString(strings.ReplaceAll(class, ".", "/"), "box")
		if err != nil {
			o.err = err.Error()
		}
	}()
	var o vmOutcome
	select {
	case o = <-done:
	case <-time.After(v.timeout):
		m.Halt(124)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		o = vmOutcome{timeout: true}
	}
	o.missing = m.MissingList()
	return o
}

// classifyVM sets r from running box() in the VM.
func classifyVM(r *result, o vmOutcome) {
	switch {
	case o.err == "" && !o.timeout && o.thrown == "" && o.result == "OK":
		r.category = catPass
	case len(o.missing) > 0:
		r.category, r.key = catMissing, o.missing[0]
		r.detail = strings.Join(o.missing, ", ")
		if o.thrown != "" {
			r.detail += "; " + firstLines(o.thrown, 2)
		}
	case o.timeout:
		r.category, r.key = catTimeout, "timeout"
	case strings.HasPrefix(o.err, "vm panic: "):
		r.category, r.key, r.detail = catCrash, truncate(firstLines(o.err, 1), 100), o.err
	case o.err != "":
		r.category, r.key, r.detail = catLinkage, template(firstLines(o.err, 1)), o.err
	case o.thrown != "":
		first := firstLines(o.thrown, 1)
		name, _, _ := strings.Cut(first, ": ")
		r.category, r.key, r.detail = catException, name, firstLines(o.thrown, 3)
		if strings.HasSuffix(name, "Error") && (strings.Contains(name, "NoSuch") || strings.Contains(name, "Linkage") ||
			strings.Contains(name, "NoClassDef") || strings.Contains(name, "Incompatible") || strings.Contains(name, "Abstract")) {
			r.category, r.key = catLinkage, name+": "+template(strings.TrimPrefix(first, name+": "))
		}
	default:
		r.category, r.key, r.detail = catWrong, truncate(template(o.result), 60), o.result
	}
}

func firstLines(s string, n int) string {
	lines := strings.SplitN(strings.TrimSpace(s), "\n", n+1)
	if len(lines) > n {
		lines = lines[:n]
	}
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.Join(lines, " | ")
}

// reportVM writes the -vm mode's report: how many of the tests that
// compile against kc's runtime library pass in kc's interpreter, the
// differential with a JVM run's results (jvm, by path, if any), and the
// failures by the API of the runtime library they need.
func reportVM(rs []*result, tag string, jvm map[string]string) string {
	var sb strings.Builder
	cats := byCategory(rs)
	run := len(rs) - cats[catSkip]
	notCompiled := cats[catUnsupported] + cats[catCheck] + cats[catCrash] + cats[catKc]
	compiled := run - notCompiled
	fmt.Fprintf(&sb, "# Kotlin's box tests in kc's interpreter\n\n")
	fmt.Fprintf(&sb, "The box tests of JetBrains/kotlin %s (`compiler/testData/codegen/box`), each compiled by kc against its own runtime library (`kc -runtime`, no JDK) and run in kc's interpreter (`internal/vm`), as `kc run` runs a program: its `box()` must return `\"OK\"`. `bench/conformance -vm` writes this file.\n\n", tag)
	fmt.Fprintf(&sb, "Of %d test files, %d are skipped and %d run. %d compile against the runtime library (%s), and of those %d pass (%s).\n\n",
		len(rs), cats[catSkip], run, compiled, pct(compiled, run), cats[catPass], pct(cats[catPass], compiled))
	if len(jvm) > 0 {
		var jvmPass, both, jvmOnly, vmOnly int
		for _, r := range rs {
			j := jvm[r.path] == catPass
			v := r.category == catPass
			switch {
			case j && v:
				both++
			case j:
				jvmOnly++
			case v:
				vmOnly++
			}
			if j {
				jvmPass++
			}
		}
		fmt.Fprintf(&sb, "Against the JVM run (kc's output, compiled against the JDK, run by BoxRunner): of the %d tests that pass there, %d pass here (%s) and %d don't; %d pass only here.\n\n",
			jvmPass, both, pct(both, jvmPass), jvmOnly, vmOnly)
	}
	fmt.Fprintf(&sb, "| Result | Tests | Share |\n|:---|---:|---:|\n")
	for _, c := range []string{catPass, catUnsupported, catCheck, catCrash, catKc, catMissing, catLinkage, catException, catWrong, catTimeout} {
		fmt.Fprintf(&sb, "| %s | %d | %s |\n", c, cats[c], pct(cats[c], run))
	}
	fmt.Fprintln(&sb)
	sections := []struct{ cat, title, key, intro string }{
		{catCheck, "Not compiling against the runtime library", "First error", "Tests kc rejects when it compiles against its runtime library instead of the JDK, by the first error: mostly a JDK class or member the library doesn't have."},
		{catMissing, "Missing runtime API", "Missing class or native", "box() asked for a class or a native method the runtime library doesn't have (the one asked for most first)."},
		{catLinkage, "Linkage errors", "Error", "A class refers to a member or class that doesn't exist, or doesn't fit, or box() wasn't found."},
		{catException, "Exceptions", "Exception", "box() threw."},
		{catWrong, "Wrong results", "Result", "box() returned something other than `\"OK\"`, with numbers replaced by n."},
		{catCrash, "Crashes", "Panic", "kc or its interpreter panicked."},
		{catUnsupported, "Unsupported features", "Feature", "Tests that use a feature kc doesn't support."},
		{catKc, "Code generation errors", "Error", "kc checked the test but failed to generate its code."},
		{catTimeout, "Timeouts", "", ""},
	}
	for _, s := range sections {
		if cats[s.cat] == 0 {
			continue
		}
		fmt.Fprintf(&sb, "## %s\n\n", s.title)
		if s.intro != "" {
			fmt.Fprintf(&sb, "%s\n\n", s.intro)
		}
		reportKeys(&sb, rs, s.cat, orDefault(s.key, "Key"), 60, false)
	}
	return sb.String()
}

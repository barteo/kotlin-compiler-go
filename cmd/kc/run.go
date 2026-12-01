package main

import (
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/driver"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/vm"
)

// run is kc run: it compiles the program in memory against kc's runtime
// library and runs its main function in kc's own VM, with no JDK. It
// returns the exit code: the program's, or kc's own for a bad command
// line (2) or compile errors (1).
//
//	kc run [-cp path] [-main class] [-D name=value] [-no-stdlib] [-nowarn] [-j N] [-time] [-cpuprofile file] files-or-dirs... [-- args...]
func run(args []string, stdout, stderr io.Writer) int {
	args, err := expandArgFiles(args)
	if err != nil {
		fmt.Fprintln(stderr, "kc run:", err)
		return 2
	}
	var progArgs []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, progArgs = args[:i], args[i+1:]
	}
	flags := flag.NewFlagSet("kc run", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var classPath string
	flags.StringVar(&classPath, "cp", "", "class path: jars and directories separated by "+string(os.PathListSeparator)+", whose bytecode runs in the VM")
	flags.StringVar(&classPath, "classpath", "", "same as -cp")
	mainClass := flags.String("main", "", "the class whose main(String[]) to run (default: the first file's)")
	noStdlib := flags.Bool("no-stdlib", false, "don't add the Kotlin standard library, found as KOTLIN_HOME or kotlinc on PATH, to the class path")
	nowarn := flags.Bool("nowarn", false, "don't report warnings")
	jobs := flags.Int("j", runtime.NumCPU(), "number of parallel compile workers")
	moduleName := flags.String("module-name", "main", "the module's name")
	timing := flags.Bool("time", false, "print how long each phase took: the compile's, then the VM's start and the program's run")
	cpuProfile := flags.String("cpuprofile", "", "write a CPU profile of the compile and the run to this file, for go tool pprof")
	missing := flags.Bool("vm-trace-missing", false, "print what the program used that kc's runtime library lacks, after it ends")
	props := map[string]string{}
	flags.Func("D", "a system property, name=value; may be repeated", func(v string) error {
		k, val, _ := strings.Cut(v, "=")
		props[k] = val
		return nil
	})
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: kc run [-cp path] [-main class] [-D name=value] [-no-stdlib] [-nowarn] [-j N] [-time] [-cpuprofile file] files-or-dirs... [-- args...]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}
	var paths []string
	for _, arg := range flags.Args() {
		err := filepath.WalkDir(arg, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && (p == arg || strings.HasSuffix(p, ".kt")) {
				paths = append(paths, p)
			}
			return nil
		})
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if len(paths) == 0 {
		fmt.Fprintf(stderr, "kc run: no .kt files in %s\n", strings.Join(flags.Args(), " "))
		return 1
	}
	if *cpuProfile != "" {
		f, err := os.Create(*cpuProfile)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer f.Close()
		if err := pprof.StartCPUProfile(f); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer pprof.StopCPUProfile()
	}
	// phase prints how long a phase took, as the compile's -time lines.
	start := time.Now()
	phase := func(name string) {
		if *timing {
			now := time.Now()
			fmt.Fprintf(stderr, "%-8s %v\n", name, now.Sub(start).Round(time.Microsecond))
			start = now
		}
	}
	opts := driver.Options{Runtime: true, Jobs: *jobs, ModuleName: *moduleName, NoWarn: *nowarn, JavaTypes: true}
	if *timing {
		opts.Timing = stderr
	}
	if classPath != "" {
		opts.ClassPath = filepath.SplitList(classPath)
	}
	if !*noStdlib && !hasStdlib(opts.ClassPath) {
		if lib, err := classpath.FindStdlib(); err == nil {
			opts.ClassPath = append(opts.ClassPath, lib)
		}
	}
	prog, warnings, err := driver.CompileMem(paths, opts)
	phase("compile")
	if !*nowarn {
		for _, w := range warnings {
			fmt.Fprintln(stderr, w)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer prog.ClassPath.Close()
	class := strings.ReplaceAll(*mainClass, ".", "/")
	if class == "" {
		class = mainOf(paths[0], prog.Classes)
	}
	if class == "" {
		fmt.Fprintln(stderr, "kc run: no main function: no class has a public static void main(String[])")
		return 1
	}
	m, err := vm.New(vm.Config{Classes: prog.Classes, ClassPath: prog.ClassPath, Stdout: stdout, Stderr: stderr, Properties: props})
	if err != nil {
		fmt.Fprintln(stderr, "kc run:", err)
		return 1
	}
	phase("vm")
	code := m.RunMain(class, progArgs)
	phase("run")
	if *missing {
		miss := m.Missing()
		for _, k := range m.MissingList() {
			fmt.Fprintf(stderr, "kc run: missing %d×: %s\n", miss[k], k)
		}
	}
	return code
}

// hasStdlib reports whether a class path has the Kotlin standard library.
func hasStdlib(cp []string) bool {
	for _, e := range cp {
		if strings.HasPrefix(filepath.Base(e), "kotlin-stdlib") {
			return true
		}
	}
	return false
}

// mainOf returns the class to run: the first file's facade if it has a
// main, else the first class with one.
func mainOf(first string, classes map[string][]byte) string {
	mains := vm.Mains(classes)
	if src, err := os.ReadFile(first); err == nil {
		if f, errs := syntax.Parse(first, string(src)); len(errs) == 0 && slices.Contains(mains, f.Facade) {
			return f.Facade
		}
	}
	if len(mains) > 0 {
		return mains[0]
	}
	return ""
}

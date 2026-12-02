package main

import (
	"archive/zip"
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

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/driver"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/vm"
)

// run is kc run: it compiles the program in memory against kc's runtime
// library and runs its main function in kc's own VM, with no JDK. It
// returns the exit code: the program's, or kc's own for a bad command
// line (2) or compile errors (1). Given a jar, it runs the jar's main
// class without compiling, as java -jar does.
//
//	kc run [-cp path] [-main class] [-D name=value] [-no-stdlib] [-nowarn] [-j N] [-time] [-cpuprofile file] files-or-dirs... [-- args...]
//	kc run [-cp path] [-main class] [-D name=value] [-no-stdlib] [-time] [-cpuprofile file] app.jar [args...]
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
		fmt.Fprintln(stderr, "       kc run [-cp path] [-main class] [-D name=value] [-no-stdlib] [-time] [-cpuprofile file] app.jar [args...]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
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
	if driver.IsJar(flags.Arg(0)) {
		return runJar(flags.Arg(0), append(flags.Args()[1:], progArgs...), jarOptions{
			classPath: classPath, mainClass: *mainClass, noStdlib: *noStdlib, props: props, missing: *missing, timing: *timing,
		}, phase, stdout, stderr)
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
	opts := driver.Options{Runtime: true, Jobs: *jobs, ModuleName: *moduleName, NoWarn: *nowarn, JavaTypes: true}
	if *timing {
		opts.Timing = stderr
	}
	if classPath != "" {
		opts.ClassPath = filepath.SplitList(classPath)
	}
	var noLib error // why the standard library wasn't found
	if !*noStdlib && !hasStdlib(opts.ClassPath) {
		if lib, err := classpath.FindStdlibOrEmbedded(); err == nil {
			opts.ClassPath = append(opts.ClassPath, lib)
		} else {
			noLib = err
		}
	}
	if *timing {
		printStdlib(stderr, opts.ClassPath)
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
		if noLib != nil {
			// Most programs need it, and its errors don't say so.
			fmt.Fprintf(stderr, "kc run: compiled without the Kotlin standard library: %v\n", noLib)
		}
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
	m, err := vm.New(vm.Config{Classes: prog.Classes, ClassPath: prog.ClassPath, Stdout: stdout, Stderr: stderr, Properties: props, Natives: libkcNatives, Libraries: []string{libkcName}})
	if err != nil {
		fmt.Fprintln(stderr, "kc run:", err)
		return 1
	}
	phase("vm")
	code := m.RunMain(class, progArgs)
	phase("run")
	if *missing {
		printMissing(m, stderr)
	}
	return code
}

// printMissing prints what the program used that the runtime library
// lacks, for -vm-trace-missing.
func printMissing(m *vm.VM, stderr io.Writer) {
	miss := m.Missing()
	for _, k := range m.MissingList() {
		fmt.Fprintf(stderr, "kc run: missing %d×: %s\n", miss[k], k)
	}
}

// jarOptions are kc run's options that apply to running a jar.
type jarOptions struct {
	classPath, mainClass string
	noStdlib, missing    bool
	timing               bool
	props                map[string]string
}

// runJar runs a jar's main class, as java -jar does: the class its
// manifest's Main-Class names (or -main), on a class path of the jar,
// its manifest's Class-Path, -cp and, unless the jar has it, the Kotlin
// standard library.
func runJar(jar string, args []string, o jarOptions, phase func(string), stdout, stderr io.Writer) int {
	manifest, err := classpath.ReadManifest(jar)
	if err != nil {
		fmt.Fprintf(stderr, "Error: Invalid or corrupt jarfile %s\n", jar)
		return 1
	}
	class := o.mainClass
	if class == "" {
		class = strings.TrimSpace(manifest["Main-Class"])
	}
	if class == "" {
		fmt.Fprintf(stderr, "no main manifest attribute, in %s\n", jar)
		return 1
	}
	entries := []string{jar}
	// As java does, Class-Path entries that don't exist are left out.
	for _, p := range classpath.ManifestClassPath(jar, manifest["Class-Path"]) {
		if _, err := os.Stat(p); err == nil {
			entries = append(entries, p)
		}
	}
	if o.classPath != "" {
		entries = append(entries, filepath.SplitList(o.classPath)...)
	}
	if !o.noStdlib && !hasStdlib(entries) && !jarHas(jar, "kotlin/Unit.class") {
		if lib, err := classpath.FindStdlibOrEmbedded(); err == nil {
			entries = append(entries, lib)
		}
	}
	if o.timing {
		printStdlib(stderr, entries)
	}
	cp, err := classpath.Open("", entries)
	if err != nil {
		fmt.Fprintln(stderr, "kc run:", err)
		return 1
	}
	defer cp.Close()
	m, err := vm.New(vm.Config{ClassPath: cp, Stdout: stdout, Stderr: stderr, Properties: o.props, Natives: libkcNatives, Libraries: []string{libkcName}})
	if err != nil {
		fmt.Fprintln(stderr, "kc run:", err)
		return 1
	}
	phase("vm")
	code := m.RunMain(strings.ReplaceAll(class, ".", "/"), args)
	phase("run")
	if o.missing {
		printMissing(m, stderr)
	}
	return code
}

// jarHas reports whether a jar has an entry.
func jarHas(jar, name string) bool {
	zr, err := zip.OpenReader(jar)
	if err != nil {
		return false
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == name {
			return true
		}
	}
	return false
}

// hasStdlib reports whether a class path has the Kotlin standard library.
func hasStdlib(cp []string) bool {
	return stdlibOf(cp) != ""
}

// stdlibOf returns a class path's Kotlin standard library entry, or "".
func stdlibOf(cp []string) string {
	for _, e := range cp {
		if e == classpath.EmbeddedStdlib || strings.HasPrefix(filepath.Base(e), "kotlin-stdlib") {
			return e
		}
	}
	return ""
}

// printStdlib prints, for -time, which standard library the program
// runs with: its jar, the one embedded in kc, or none.
func printStdlib(w io.Writer, cp []string) {
	lib := stdlibOf(cp)
	switch lib {
	case "":
		lib = "none"
	case classpath.EmbeddedStdlib:
		lib = "embedded " + classfile.KotlinVersion
	}
	fmt.Fprintf(w, "%-8s %s\n", "stdlib", lib)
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

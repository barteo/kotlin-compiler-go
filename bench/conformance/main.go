// Command conformance runs the Kotlin compiler's own tests against kc,
// and ranks the ways kc fails them.
//
//	go run ./bench/conformance -mode box -kotlin dir -tag v2.4.21 -kc bin/kc \
//	    -stdlib kotlin-stdlib.jar -test kotlin-test.jar -reflect kotlin-reflect.jar \
//	    -o bench/results/box.md -tsv bench/results/box.tsv
//
// dir is a checkout of JetBrains/kotlin (bench/kotlin-tests.sh makes a
// sparse one). The box mode compiles each test of
// compiler/testData/codegen/box with kc, split into its modules and
// files and with the helpers its directives add, as the test
// infrastructure does, and runs its box(), which must return "OK", in a
// fresh class loader of a long-lived JVM (BoxRunner.java). The
// diagnostics mode compiles the JVM tests of compiler/testData/diagnostics
// without their markup, and compares what kc rejects with what kotlinc
// does: its errors, and the lines of the errors the markup marks. Both
// sort the results into categories, rank the keys of each, and write one
// line per test to a TSV file, which -baseline compares a later run with.
//
// -kotlinc runs the tests (a -sample of them: it is slow) through the
// same steps with kotlinc instead of kc, which checks the harness
// itself: they must all pass.
//
// kc compiles on -j long-lived kc -serve processes (serve.go), which
// keep the JDK's index and the library classes they read from test to
// test: most of a test's compile is that work. -serve=false starts a kc
// process for each module instead.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

func main() {
	mode := flag.String("mode", "box", "box or diagnostics")
	kotlin := flag.String("kotlin", "", "checkout of JetBrains/kotlin")
	tag := flag.String("tag", "", "the checkout's tag, for the report")
	kc := flag.String("kc", "bin/kc", "the kc binary")
	kotlinc := flag.String("kotlinc", "", "compile with this kotlinc command instead of kc, to check the harness")
	stdlib := flag.String("stdlib", "", "kotlin-stdlib.jar")
	reflectJar := flag.String("reflect", "", "kotlin-reflect.jar")
	kotlinTest := flag.String("test", "", "kotlin-test.jar, which the box tests' kotlin.test functions are in")
	annotations := flag.String("annotations", "", "annotations-13.0.jar, the JetBrains annotations (org.jetbrains.annotations), which the test infrastructure puts on every test's class path")
	annotationsJVM := flag.String("annotations-jvm", "", "kotlin-annotations-jvm.jar, which the diagnostics tests with WITH_KOTLIN_JVM_ANNOTATIONS compile against")
	java := flag.String("java", "java", "the java command")
	javac := flag.String("javac", "javac", "the javac command")
	out := flag.String("o", "", "the Markdown report to write")
	tsv := flag.String("tsv", "", "the TSV file of results to write")
	baseline := flag.String("baseline", "", "a TSV file of an earlier run to compare with, read before -tsv is written; the harness fails if a test stopped passing")
	filter := flag.String("filter", "", "only the tests whose path, relative to the suite, starts with this")
	list := flag.String("list", "", "only the tests whose paths, relative to the suite, this file lists, one a line (the first field of a TSV line; # starts a comment)")
	strayErrs := flag.String("errors", "", "diagnostics mode: the TSV file to write kc's errors on lines without an expected diagnostic to (path, category, file:line, message)")
	marksOut := flag.String("marks", "", "diagnostics mode: the TSV file to write each expected diagnostic to, with whether kc reported an error on its line, or for a warning that warning (path, category, file:line, name, severity, hit or miss, and a missed diagnostic's cause)")
	missedOut := flag.String("missed", "", "diagnostics mode: the TSV file to write the expected errors kc didn't report on their lines to (path, file:line, name, cause)")
	missedBase := flag.String("missed-baseline", "", "diagnostics mode: a -missed file of an earlier run to compare with, read before -missed is written; with -baseline, the harness fails if an expected error kc reported on its line is missed")
	misnamedOut := flag.String("misnamed", "", "diagnostics mode: the TSV file to write the expected errors kc didn't report under their names on their lines to (path, file:line, name, and kc's names of the errors on the line, or \"missed\" if none)")
	misnamedBase := flag.String("misnamed-baseline", "", "diagnostics mode: a -misnamed file of an earlier run to compare with, read before -misnamed is written; with -baseline, the harness fails if an expected error kc reported under its name on its line no longer is")
	missedWarnsOut := flag.String("missed-warnings", "", "diagnostics mode: the TSV file to write the expected warnings kc didn't report on their lines to (path, file:line, name, cause)")
	missedWarnsBase := flag.String("missed-warnings-baseline", "", "diagnostics mode: a -missed-warnings file of an earlier run to compare with, read before -missed-warnings is written; with -baseline, the harness fails if an expected warning kc reported on its line is missed")
	strayWarns := flag.String("warnings", "", "diagnostics mode: the TSV file to write kc's warnings on lines that don't expect them to (path, category, file:line, name, message)")
	sample := flag.Int("sample", 0, "run this many tests, chosen at random among those not skipped")
	seed := flag.Uint64("seed", 1, "the seed of -sample")
	jobs := flag.Int("j", runtime.NumCPU(), "tests compiled at a time")
	jvms := flag.Int("jvms", max(2, runtime.NumCPU()/2), "JVMs running tests")
	timeout := flag.Duration("timeout", 10*time.Second, "how long a test's box() may run")
	work := flag.String("work", filepath.Join(os.TempDir(), "kc-conformance"), "directory for the compiled tests")
	keep := flag.Bool("keep", false, "keep the compiled tests in -work")
	useVM := flag.Bool("vm", false, "box mode: compile the tests against kc's runtime library (kc -runtime) instead of a JDK, and run box() in kc's interpreter in this process instead of a JVM; -jvm-results makes the report a differential one")
	jvmResults := flag.String("jvm-results", "", "-vm mode: the TSV file of a run on the JVM (bench/results/box.tsv) to compare with in the report")
	serve := flag.Bool("serve", true, "compile on -j long-lived kc -serve processes, which keep the class path and the standard library's classes they read from test to test, instead of a kc process a module")
	flag.Parse()
	if *kotlin == "" || *stdlib == "" {
		flag.Usage()
		os.Exit(2)
	}
	if *kotlinc == "" {
		abs, err := filepath.Abs(*kc)
		if err != nil {
			log.Fatal(err)
		}
		*kc = abs
	}
	libs := []string{*stdlib}
	if *kotlinTest != "" {
		libs = append(libs, *kotlinTest)
	}
	comp := &compiler{kc: *kc, kotlinc: *kotlinc, javac: *javac, libs: libs, reflect: *reflectJar, annotations: *annotations, annotationsJVM: *annotationsJVM, timeout: 2 * time.Minute,
		checkerSets: *mode == "diagnostics", runtime: *useVM}
	if *serve && *kotlinc == "" {
		comp.servers = newKcPool(*kc, *jobs)
		defer comp.servers.close()
	}
	if err := os.RemoveAll(*work); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*work, 0o755); err != nil {
		log.Fatal(err)
	}
	// Read before the run, whose TSV may replace it.
	var baselineData []byte
	if *baseline != "" {
		var err error
		if baselineData, err = os.ReadFile(*baseline); err != nil {
			log.Fatal(err)
		}
	}
	var missedData []byte
	if *missedBase != "" {
		if *baseline == "" {
			log.Fatal("-missed-baseline needs -baseline")
		}
		var err error
		if missedData, err = os.ReadFile(*missedBase); err != nil {
			log.Fatal(err)
		}
	}
	var misnamedData []byte
	if *misnamedBase != "" {
		if *baseline == "" {
			log.Fatal("-misnamed-baseline needs -baseline")
		}
		var err error
		if misnamedData, err = os.ReadFile(*misnamedBase); err != nil {
			log.Fatal(err)
		}
	}
	var missedWarnsData []byte
	if *missedWarnsBase != "" {
		if *baseline == "" {
			log.Fatal("-missed-warnings-baseline needs -baseline")
		}
		var err error
		if missedWarnsData, err = os.ReadFile(*missedWarnsBase); err != nil {
			log.Fatal(err)
		}
	}
	start := time.Now()

	var suite string
	var skip func(*test) string
	switch *mode {
	case "box":
		suite = filepath.Join(*kotlin, "compiler/testData/codegen/box")
		skip = boxSkip
	case "diagnostics":
		suite = filepath.Join(*kotlin, "compiler/testData/diagnostics")
		skip = diagSkip
	default:
		log.Fatalf("unknown -mode %s", *mode)
	}
	tests, err := findTests(suite, *mode, *filter)
	if err != nil {
		log.Fatal(err)
	}
	if *list != "" {
		if tests, err = filterList(tests, *list); err != nil {
			log.Fatal(err)
		}
	}
	if *sample > 0 {
		var run []*test
		for _, t := range tests {
			if skip(t) == "" {
				run = append(run, t)
			}
		}
		r := rand.New(rand.NewPCG(*seed, 0))
		r.Shuffle(len(run), func(i, j int) { run[i], run[j] = run[j], run[i] })
		tests = run[:min(*sample, len(run))]
		slices.SortFunc(tests, func(a, b *test) int { return strings.Compare(a.path, b.path) })
	}
	fmt.Fprintf(os.Stderr, "%d tests\n", len(tests))

	var rs []*result
	var report string
	var missed, misnamed, missedWarns []string // diagnostics mode: missedLines, misnamedLines, missedWarningLines
	good := func(cat string) bool { return cat == catPass }
	switch {
	case *mode == "box" && *useVM:
		c := &boxConfig{
			suite:   suite,
			helpers: filepath.Join(*kotlin, "compiler/testData/diagnostics/helpers"),
			work:    *work,
			jobs:    *jobs,
			keep:    *keep,
			comp:    comp,
			vm:      &vmRunner{libs: libs, reflect: *reflectJar, timeout: *timeout},
		}
		rs = runBox(c, tests)
		var jvmCats map[string]string
		if *jvmResults != "" {
			data, err := os.ReadFile(*jvmResults)
			if err != nil {
				log.Fatal(err)
			}
			jvmCats = baselineCategories(data)
		}
		report = reportVM(rs, *tag, jvmCats)
	case *mode == "box":
		classes := filepath.Join(*work, "runner")
		src := filepath.Join(filepath.Dir(must(os.Executable())), "BoxRunner.java")
		if _, err := os.Stat(src); err != nil {
			src = "bench/conformance/BoxRunner.java"
		}
		if err := buildRunner(*javac, src, classes); err != nil {
			log.Fatal(err)
		}
		p := newPool(&runnerConfig{java: *java, classes: classes, libs: libs, reflect: *reflectJar, timeout: *timeout}, *jvms)
		c := &boxConfig{
			suite:   suite,
			helpers: filepath.Join(*kotlin, "compiler/testData/diagnostics/helpers"),
			work:    *work,
			jobs:    *jobs,
			keep:    *keep,
			comp:    comp,
			pool:    p,
		}
		rs = runBox(c, tests)
		p.close()
		report = reportBox(rs, *tag, *kotlinc != "")
	case *mode == "diagnostics":
		c := &diagConfig{kotlin: *kotlin, suite: suite, work: *work, jobs: *jobs, keep: *keep, comp: comp, strayErrs: *strayErrs, marks: *marksOut, strayWarns: *strayWarns}
		if c.stdlibOnly, c.stdlibOnlyPackages, err = stdlibOnlyNames(*stdlib); err != nil {
			log.Fatal(err)
		}
		comp.minimalStdlib = filepath.Join(*work, "minimal-stdlib.jar")
		if _, err := writeMinimalStdlib(*stdlib, comp.minimalStdlib); err != nil {
			log.Fatal(err)
		}
		if err := comp.buildForeign(*kotlin, *work); err != nil {
			log.Fatal(err)
		}
		if rs, report, err = runDiagnostics(c, tests, *tag); err != nil {
			log.Fatal(err)
		}
		missed, misnamed, missedWarns = c.missed, c.misnamed, c.missedWarns
		good = func(cat string) bool { return cat == catRejectsInvalid || cat == catAcceptsValid }
	}
	elapsed := time.Since(start).Round(time.Second)
	fmt.Fprintf(os.Stderr, "%d tests in %v\n", len(rs), elapsed)
	for cat, n := range byCategory(rs) {
		fmt.Fprintf(os.Stderr, "  %-22s %d\n", cat, n)
	}
	if *out != "" {
		if err := os.WriteFile(*out, []byte(report), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	if *tsv != "" {
		if err := writeTSV(*tsv, rs); err != nil {
			log.Fatal(err)
		}
	}
	if *missedOut != "" {
		data := missedHeader + "\n" + strings.Join(missed, "\n") + "\n"
		if err := os.WriteFile(*missedOut, []byte(data), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	if *misnamedOut != "" {
		data := misnamedHeader + "\n" + strings.Join(misnamed, "\n") + "\n"
		if err := os.WriteFile(*misnamedOut, []byte(data), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	if *missedWarnsOut != "" {
		data := missedHeader + "\n" + strings.Join(missedWarns, "\n") + "\n"
		if err := os.WriteFile(*missedWarnsOut, []byte(data), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	var failed []error
	if *baseline != "" {
		if err := compareBaseline(*baseline, baselineData, rs, good); err != nil {
			failed = append(failed, err)
		}
	}
	if *missedBase != "" {
		if err := compareMissed("errors", *missedBase, missedData, baselineCategories(baselineData), rs, missed); err != nil {
			failed = append(failed, err)
		}
	}
	if *misnamedBase != "" {
		if err := compareMissed("named errors", *misnamedBase, misnamedData, baselineCategories(baselineData), rs, misnamed); err != nil {
			failed = append(failed, err)
		}
	}
	if *missedWarnsBase != "" {
		if err := compareMissed("warnings", *missedWarnsBase, missedWarnsData, baselineCategories(baselineData), rs, missedWarns); err != nil {
			failed = append(failed, err)
		}
	}
	if err := errors.Join(failed...); err != nil {
		log.Fatal(err)
	}
}

// findTests reads the suite's test files under filter.
func findTests(suite, mode, filter string) ([]*test, error) {
	var tests []*test
	err := filepath.WalkDir(suite, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(suite, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() || !strings.HasSuffix(p, ".kt") || !strings.HasPrefix(rel, filter) {
			return nil
		}
		if mode == "diagnostics" && !isDiagTest(rel) {
			return nil
		}
		t, err := readTest(p, rel)
		if err != nil {
			return err
		}
		tests = append(tests, t)
		return nil
	})
	return tests, err
}

// filterList returns the tests whose paths the file at name lists.
func filterList(tests []*test, name string) ([]*test, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	paths := map[string]bool{}
	for _, l := range strings.Split(string(data), "\n") {
		l, _, _ = strings.Cut(l, "#")
		if f := strings.Fields(l); len(f) > 0 {
			paths[f[0]] = true
		}
	}
	var out []*test
	for _, t := range tests {
		if paths[t.path] {
			out = append(out, t)
		}
	}
	return out, nil
}

func must[T any](v T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return v
}

// reportBox writes the box mode's report.
func reportBox(rs []*result, tag string, kotlinc bool) string {
	var sb strings.Builder
	cats := byCategory(rs)
	run := len(rs) - cats[catSkip]
	compilerName := "kc"
	if kotlinc {
		compilerName = "kotlinc (the harness's self-check)"
	}
	fmt.Fprintf(&sb, "# Kotlin's box tests on %s\n\n", compilerName)
	fmt.Fprintf(&sb, "The box tests of JetBrains/kotlin %s (`compiler/testData/codegen/box`), each compiled by %s and run: its `box()` must return `\"OK\"`. `bench/kotlin-tests.sh box` writes this file, and [docs/conformance.md](../../docs/conformance.md) explains it.\n\n", tag, compilerName)
	fmt.Fprintf(&sb, "Of %d test files, %d are skipped and %d run. %d pass (%s).\n\n", len(rs), cats[catSkip], run, cats[catPass], pct(cats[catPass], run))
	fmt.Fprintf(&sb, "| Result | Tests | Share |\n|:---|---:|---:|\n")
	order := []string{catPass, catUnsupported, catCheck, catCrash, catKc, catVerify, catLinkage, catException, catWrong, catTimeout}
	for _, c := range order {
		fmt.Fprintf(&sb, "| %s | %d | %s |\n", c, cats[c], pct(cats[c], run))
	}
	fmt.Fprintln(&sb)

	fmt.Fprintf(&sb, "## Skipped\n\nTests for other backends, that kotlinc's JVM backend ignores, or that need what the harness doesn't do: language features off by default, compiler options, Java sources, or modules other than plain dependencies.\n\n")
	reportKeys(&sb, rs, catSkip, "Reason", 30, false)

	fmt.Fprintf(&sb, "## By directory\n\n*Bad bytecode* is VerifyError and linkage errors; *wrong* is a wrong result, an exception or a timeout.\n\n")
	type dirCount struct {
		dir string
		m   map[string]int
		run int
	}
	dirs := map[string]*dirCount{}
	for _, r := range rs {
		if r.category == catSkip {
			continue
		}
		d := dirs[topDir(r.path)]
		if d == nil {
			d = &dirCount{dir: topDir(r.path), m: map[string]int{}}
			dirs[d.dir] = d
		}
		d.m[r.category]++
		d.run++
	}
	var dl []*dirCount
	for _, d := range dirs {
		dl = append(dl, d)
	}
	slices.SortFunc(dl, func(a, b *dirCount) int {
		if a.run != b.run {
			return b.run - a.run
		}
		return strings.Compare(a.dir, b.dir)
	})
	fmt.Fprintf(&sb, "| Directory | Run | Pass | Unsupported | Check error | Crash | Bad bytecode | Wrong |\n|:---|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, d := range dl {
		fmt.Fprintf(&sb, "| %s | %d | %d | %d | %d | %d | %d | %d |\n", d.dir, d.run, d.m[catPass], d.m[catUnsupported], d.m[catCheck],
			d.m[catCrash]+d.m[catKc], d.m[catVerify]+d.m[catLinkage], d.m[catWrong]+d.m[catException]+d.m[catTimeout])
	}
	fmt.Fprintln(&sb)

	sections := []struct{ cat, title, key, intro string }{
		{catUnsupported, "Unsupported features", "Feature", "Tests that use a feature kc doesn't support, or syntax its parser doesn't, by the features the parser (with error recovery) and the checker found. A test counts for each; *Only blocker* counts the tests it is the only one found in."},
		{catCheck, "Check errors", "First error", "Tests kotlinc compiles that kc's checker rejects, by its first error, with names replaced by _."},
		{catCrash, "Crashes", "Panic", "kc panicked, ran out of stack or timed out, or code generation recovered from a panic. The panics name kc's innermost function."},
		{catKc, "Code generation errors", "Error", "kc checked the test but failed to generate its code."},
		{catVerify, "VerifyError", "Error", "The JVM rejected a class kc wrote."},
		{catLinkage, "Linkage errors", "Error", "A class kc wrote refers to a member or class that doesn't exist, or doesn't fit."},
		{catException, "Exceptions", "Exception", "box() threw."},
		{catWrong, "Wrong results", "Result", "box() returned something other than `\"OK\"`, with numbers replaced by n."},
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
		limit := 40
		if s.cat == catCrash {
			limit = 1000
		}
		reportKeys(&sb, rs, s.cat, orDefault(s.key, "Key"), limit, s.cat == catUnsupported)
		if s.cat == catUnsupported {
			fmt.Fprintf(&sb, "### Greedy order\n\nAt each step, the feature that unblocks the most tests given the ones before it. A test is unblocked when every feature found in it is; it can still fail later.\n\n")
			reportGreedy(&sb, rs, 30)
		}
	}
	return sb.String()
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

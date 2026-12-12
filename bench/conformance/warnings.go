package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// parseKcLine reads a diagnostic that kc -features printed: path,
// line:col, severity, name, unsupported feature and message, separated by
// tabs. It returns the diagnostic, whether it is a warning, and whether
// the line is one.
func parseKcLine(line string, byPath map[string]string) (d diag, warning, ok bool) {
	f := strings.SplitN(line, "\t", 6)
	if len(f) != 6 || f[2] != "error" && f[2] != "warning" {
		return diag{}, false, false
	}
	var l, col int
	fmt.Sscanf(f[1], "%d:%d", &l, &col)
	file := byPath[f[0]]
	if file == "" {
		file = filepath.Base(f[0])
	}
	return diag{file: file, line: l, name: f[3], feature: f[4], msg: f[5]}, f[2] == "warning", true
}

// kcWarnings returns the warnings that kc -features printed.
func kcWarnings(out string, byPath map[string]string) []diag {
	var ws []diag
	for _, line := range strings.Split(out, "\n") {
		if d, warning, ok := parseKcLine(line, byPath); ok && warning {
			ws = append(ws, d)
		}
	}
	return ws
}

// defaultUnused are the warnings that kotlinc's test infrastructure
// switches off for every diagnostics test (DEFAULT_UNUSED_DIAGNOSTICS of
// compiler/tests-common-new's BaseDiagnosticConfiguration.kt, a default
// DIAGNOSTICS directive of -NAME each), unless the test's directory or its
// own DIAGNOSTICS directive switches them on again: kotlinc reports them,
// but the markup of the other tests leaves them out.
var defaultUnused = []string{
	"UNUSED_VARIABLE",
	"UNUSED_PARAMETER",
	"UNUSED_ANONYMOUS_PARAMETER",
	"UNUSED_DESTRUCTURED_PARAMETER_ENTRY",
	"UNUSED_TYPEALIAS_PARAMETER",
	"UNUSED_VALUE",
	"UNUSED_CHANGED_VALUE",
	"UNUSED_EXPRESSION",
	"UNUSED_LAMBDA_EXPRESSION",
}

// pathDiagnostics are the DIAGNOSTICS values that kotlinc's test
// infrastructure gives the tests under a directory, after its default
// one and before the test's own: those of the forTestsMatching blocks of
// BaseDiagnosticConfiguration.kt (configureCommonDiagnosticTestPaths) at
// the tag, "+unused" standing for defaultUnused. The directories are
// relative to compiler/testData, and the deepest that matches comes last.
var pathDiagnostics = []struct {
	dir    string
	values []string
}{
	{"diagnostics/tests/controlFlowAnalysis/", []string{"+unused"}},
	{"diagnostics/tests/extraCheckers/", []string{"+unused"}},
	{"diagnostics/tests/crv/", []string{"+unused", "-UNUSED_VARIABLE"}},
	{"diagnostics/tests/crvFull/", []string{"+unused", "-UNUSED_VARIABLE"}},
}

// switchedOff returns the names of the diagnostics that test t, with
// marks ms, switches off: defaultUnused but for those its directory or
// its DIAGNOSTICS directive switches on, those its DIAGNOSTICS directive
// switches off, -NAME, ERROR_SUPPRESSION with
// DONT_WARN_ON_ERROR_SUPPRESSION, and NEWER_VERSION_IN_SINCE_KOTLIN with
// API_VERSION, which kotlinc's FirDiagnosticsHandler drops then. A mark
// of a warning switches it on, as the markup can't expect a warning the
// test switches off.
func switchedOff(t *test, ms []mark) map[string]bool {
	off := map[string]bool{}
	for _, n := range defaultUnused {
		off[n] = true
	}
	apply := func(f string) {
		if n, ok := strings.CutPrefix(f, "-"); ok {
			off[n] = true
		} else if n, ok := strings.CutPrefix(f, "+"); ok {
			if n == "unused" {
				for _, u := range defaultUnused {
					delete(off, u)
				}
			} else {
				delete(off, n)
			}
		}
	}
	p := t.testDataPath()
	for _, d := range pathDiagnostics {
		if strings.HasPrefix(p, d.dir) {
			for _, f := range d.values {
				apply(f)
			}
		}
	}
	for _, v := range t.values("DIAGNOSTICS") {
		for _, f := range strings.Fields(v) {
			apply(f)
		}
	}
	for _, n := range defaultUnused {
		if slices.ContainsFunc(ms, func(m mark) bool { return m.name == n }) {
			delete(off, n)
		}
	}
	if _, ok := t.directives["DONT_WARN_ON_ERROR_SUPPRESSION"]; ok {
		off["ERROR_SUPPRESSION"] = true
	}
	if _, ok := t.directives["API_VERSION"]; ok {
		off["NEWER_VERSION_IN_SINCE_KOTLIN"] = true
	}
	return off
}

// warnHit reports whether kc reported the expected warning e on its line.
func (dt *diagTest) warnHit(e mark) bool {
	return slices.ContainsFunc(dt.kcWarns, func(d diag) bool { return d.file == e.file && d.line == e.line && d.name == e.name })
}

// strayWarnings returns kc's warnings on lines that don't expect them,
// but those the test switches off and those of the helper files, whose
// diagnostics the tests don't check.
func (dt *diagTest) strayWarnings() []diag {
	var ds []diag
	for _, d := range dt.kcWarns {
		if dt.off[d.name] || dt.off["warnings"] || strings.HasPrefix(d.file, "helpers/") {
			continue
		}
		if !slices.ContainsFunc(dt.marks, func(m mark) bool { return m.file == d.file && m.line == d.line && m.name == d.name }) {
			ds = append(ds, d)
		}
	}
	return ds
}

// compiled reports whether kc compiled test i to its diagnostics: it
// didn't crash or find an unsupported feature.
func compiled(r *result, dt *diagTest) bool {
	return dt != nil && r.category != catUnsupported && r.category != catCrash && r.category != catSkip && r.category != catKc
}

// writeStrayWarnings writes kc's warnings on lines that don't expect
// them as TSV: the test's path, its category, file:line, the warning's
// name and its message.
func writeStrayWarnings(name string, rs []*result, dts []*diagTest) error {
	var sb strings.Builder
	for i, dt := range dts {
		if !compiled(rs[i], dt) {
			continue
		}
		for _, d := range dt.strayWarnings() {
			msg := strings.NewReplacer("\t", " ", "\n", " ").Replace(d.msg)
			fmt.Fprintf(&sb, "%s\t%s\t%s:%d\t%s\t%s\n", rs[i].path, rs[i].category, d.file, d.line, d.name, msg)
		}
	}
	return os.WriteFile(name, []byte(sb.String()), 0o644)
}

// reportWarnings writes the report's section on warnings: for each
// warning kc reports, how many of those the tests expect it reports on
// their lines, and how many it reports elsewhere; then the warnings the
// tests expect that kc doesn't report.
func reportWarnings(sb *strings.Builder, c *diagConfig, rs []*result, dts []*diagTest) {
	type counts struct{ expected, hit, stray int }
	byName := map[string]*counts{}
	get := func(n string) *counts {
		if byName[n] == nil {
			byName[n] = &counts{}
		}
		return byName[n]
	}
	reported := map[string]bool{}
	var expected, hit, stray int
	for i, dt := range dts {
		if !compiled(rs[i], dt) {
			continue
		}
		for _, m := range dt.marks {
			if c.sev[m.name] != sevWarning {
				continue
			}
			expected++
			get(m.name).expected++
			if dt.warnHit(m) {
				hit++
				get(m.name).hit++
			}
		}
		for _, d := range dt.kcWarns {
			reported[d.name] = true
		}
		for _, d := range dt.strayWarnings() {
			stray++
			get(d.name).stray++
		}
	}
	fmt.Fprintf(sb, "## Warnings\n\n")
	fmt.Fprintf(sb, "Of the tests kc compiled, warnings don't decide the category: those are about errors. kc reports %d of the %d warnings the tests expect (%s) on their lines, and %d warnings on lines that don't expect them, but for those a test's `DIAGNOSTICS` directive switches off.\n\n",
		hit, expected, pct(hit, expected), stray)
	var names []string
	for n := range reported {
		names = append(names, n)
	}
	for n, k := range byName {
		if k.hit > 0 && !reported[n] {
			names = append(names, n)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		if d := get(b).expected - get(a).expected; d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	// Only the warnings kc misses on a line, or reports elsewhere: the rest work.
	gaps := slices.DeleteFunc(slices.Clone(names), func(n string) bool {
		k := get(n)
		return k.hit == k.expected && k.stray == 0
	})
	fmt.Fprintf(sb, "Of the %d warnings kc reports, %d are on every line the tests expect them and nowhere else; the table lists the other %d.\n\n",
		len(names), len(names)-len(gaps), len(gaps))
	if len(gaps) > 0 {
		fmt.Fprintf(sb, "| Warning kc reports | Expected | On their lines | Elsewhere |\n|:---|---:|---:|---:|\n")
		for _, n := range gaps {
			k := get(n)
			fmt.Fprintf(sb, "| `%s` | %d | %d | %d |\n", n, k.expected, k.hit, k.stray)
		}
		fmt.Fprintln(sb)
	}
	type kc struct {
		key string
		n   int
	}
	var backlog []kc
	for n, k := range byName {
		if !reported[n] && k.expected > 0 {
			backlog = append(backlog, kc{n, k.expected})
		}
	}
	slices.SortFunc(backlog, func(a, b kc) int {
		if a.n != b.n {
			return b.n - a.n
		}
		return strings.Compare(a.key, b.key)
	})
	fmt.Fprintf(sb, "The warnings the tests expect that kc doesn't report, as a backlog.\n\n")
	fmt.Fprintf(sb, "| Warning | Count |\n|:---|---:|\n")
	for i, w := range backlog {
		if i == 30 {
			fmt.Fprintf(sb, "| *%d more* | |\n", len(backlog)-i)
			break
		}
		fmt.Fprintf(sb, "| `%s` | %d |\n", w.key, w.n)
	}
	fmt.Fprintln(sb)
}

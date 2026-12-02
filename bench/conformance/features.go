package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// languageSettings is the file of the checkout that declares the language
// features (enum class LanguageFeature) and the latest stable language
// version, relative to the checkout.
const languageSettings = "core/language.version-settings/src/org/jetbrains/kotlin/config/LanguageVersionSettings.kt"

// defaultOn tells, for each language feature of the Kotlin the tests are
// for, whether it is on by default: its sinceVersion is the latest stable
// language version or earlier. kc follows that Kotlin, so a LANGUAGE
// directive that turns a feature on that is on, or off that is off,
// changes nothing; one that turns on a feature still experimental (no
// sinceVersion, or a later one), turns off one that is on, or names one
// that doesn't exist, asks for what kc doesn't do. main sets it with
// readLanguageFeatures.
var defaultOn map[string]bool

var (
	featureRE      = regexp.MustCompile(`(?m)^    ([A-Z]\w*)\(\s*(?:sinceVersion\s*=\s*)?(?:KOTLIN_(\d+)_(\d+)|(null))\b`)
	latestStableRE = regexp.MustCompile(`val LATEST_STABLE\s*=\s*KOTLIN_(\d+)_(\d+)`)
)

// readLanguageFeatures reads which language features are on by default
// from the checkout's languageSettings.
func readLanguageFeatures(kotlin string) (map[string]bool, error) {
	src, err := os.ReadFile(filepath.Join(kotlin, languageSettings))
	if err != nil {
		return nil, err
	}
	return parseLanguageFeatures(string(src))
}

// parseLanguageFeatures parses the source of languageSettings.
func parseLanguageFeatures(src string) (map[string]bool, error) {
	m := latestStableRE.FindStringSubmatch(src)
	if m == nil {
		return nil, fmt.Errorf("%s: no LATEST_STABLE", languageSettings)
	}
	latest := version(m[1], m[2])
	// The features are the enum's entries, before its first ;.
	start := strings.Index(src, "enum class LanguageFeature(")
	if start < 0 {
		return nil, fmt.Errorf("%s: no enum class LanguageFeature", languageSettings)
	}
	src = src[start:]
	if end := strings.Index(src, "\n    ;"); end >= 0 {
		src = src[:end]
	}
	on := map[string]bool{}
	for _, m := range featureRE.FindAllStringSubmatch(src, -1) {
		on[m[1]] = m[4] == "" && version(m[2], m[3]) <= latest
	}
	if len(on) == 0 {
		return nil, fmt.Errorf("%s: no language features", languageSettings)
	}
	return on, nil
}

func version(major, minor string) int {
	a, _ := strconv.Atoi(major)
	b, _ := strconv.Atoi(minor)
	return a*100 + b
}

// changesNothing reports whether the LANGUAGE directive's value f, such
// as +ContextParameters, leaves the feature as it is by default.
func changesNothing(f string) bool {
	if len(f) < 2 || (f[0] != '+' && f[0] != '-') {
		return false
	}
	on, ok := defaultOn[f[1:]]
	return ok && on == (f[0] == '+')
}

// pathLanguage are the language features kotlinc's test infrastructure
// gives the tests under a directory, whether or not their LANGUAGE
// directive names them: the LANGUAGE values of the forTestsMatching
// blocks of compiler/tests-common-new's BaseDiagnosticConfiguration.kt
// (configureCommonDiagnosticTestPaths) at the tag. The directories are
// relative to compiler/testData. No block of the box tests'
// (BaseCodegenConfiguration.kt, CommonCodegenConfiguration.kt) gives one.
// The tests under one with an experimental feature are skipped like those
// whose directive turns it on.
var pathLanguage = []struct{ dir, feature string }{
	{"diagnostics/tests/crv/", "+UnnamedLocalVariables"},
	{"diagnostics/tests/crvFull/", "+UnnamedLocalVariables"},
	{"diagnostics/tests/crvFull/contracts/", "+AllowReturnsResultOfContract"},
	{"diagnostics/tests/contextSensitiveResolutionUsingExpectedType/", "+ContextSensitiveResolutionUsingExpectedType"},
	{"diagnostics/testsWithStdLib/properties/backingField/", "+ExplicitBackingFields"},
	{"diagnostics/tests/multiplatform/", "+MultiPlatformProjects"},
	{"diagnostics/tests/nestedTypeAliases/", "+NestedTypeAliases"},
	{"diagnostics/tests/collectionLiterals/", "+CollectionLiterals"},
	{"diagnostics/tests/strictEquals/enabled/", "+StrictEquals"},
	{"diagnostics/tests/richErrors/", "+RichErrors"},
}

// pathSkips are the directories, relative to compiler/testData, whose
// tests need a compiler option kc doesn't have, which kotlinc's test
// classes give them.
var pathSkips = []struct{ dir, reason string }{
	// The regression tests of the Java facade over a syntax tree,
	// compiler/java-direct, whose JavaUsingAst test classes run the
	// diagnostics and box tests with USE_JAVA_DIRECT (-Xjava-direct).
	// No directive asks for it, and kotlinc's PSI-based facade, which
	// kc follows, disagrees with their RUN_PIPELINE_TILL.
	{"diagnostics/tests/jvm/javaDirect/", "-Xjava-direct"},
	{"codegen/box/javaDirect/", "-Xjava-direct"},
}

// testDataPath is the test's path relative to compiler/testData.
func (t *test) testDataPath() string { return t.root + t.path }

// pathSkip returns why a directive the test infrastructure gives the
// test for its directory keeps the harnesses from running it, or "".
func pathSkip(t *test) string {
	p := t.testDataPath()
	for _, d := range pathLanguage {
		if strings.HasPrefix(p, d.dir) && !changesNothing(d.feature) {
			return "LANGUAGE " + d.feature + " (directory)"
		}
	}
	for _, d := range pathSkips {
		if strings.HasPrefix(p, d.dir) {
			return d.reason
		}
	}
	return ""
}

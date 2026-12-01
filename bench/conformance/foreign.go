package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// foreignSuite holds the tests of Java's nullability annotations, those
// of third parties (JSR-305, jSpecify, androidx, ...) among them, which
// kotlinc's test infrastructure compiles against the annotations' sources
// in the checkout's third-party/ (see foreignRoots).
const foreignSuite = "foreignAnnotationsTests/"

// foreignRoots are the annotation sources, relative to the checkout, that
// the tests of each of the suite's directories compile against, as
// kotlinc's AbstractForeignAnnotationsTest gives them (ANNOTATIONS_PATH),
// with JSR-305's (JvmForeignAnnotationsConfigurator's jsr305 jar), which
// all of them get.
var foreignRoots = []struct{ prefix, root string }{
	{foreignSuite + "tests/", "third-party/annotations"},
	{foreignSuite + "java8Tests/", "third-party/java8-annotations"},
	{foreignSuite + "java11Tests/", "third-party/java9-annotations"},
}

// foreignJSR305 is JSR-305's sources, relative to the checkout, and
// foreignJSR305Test the nicknames and defaults of JSR-305 that the tests
// use (MyNonnull, test.NonNullApi), which the test infrastructure gives
// them with WITH_JSR305_TEST_ANNOTATIONS.
const (
	foreignJSR305     = "third-party/jsr305"
	foreignJSR305Test = "compiler/testData/diagnostics/helpers/jsr305_test_annotations"
)

// foreignSkip returns why a test of foreignSuite isn't run, or "": kc has
// kotlinc's default report levels of the annotations and no options to
// change them (-Xjsr305, -Xjspecify-annotations,
// -Xnullability-annotations), so a test that sets one other than its
// default is skipped.
func foreignSkip(t *test) string {
	if !strings.HasPrefix(t.path, foreignSuite) {
		return ""
	}
	for _, d := range []struct{ name, def string }{{"JSPECIFY_STATE", "strict"}, {"JSR305_GLOBAL_REPORT", "warn"}} {
		for _, v := range t.values(d.name) {
			if v != d.def {
				return d.name + ": " + v
			}
		}
	}
	for _, d := range []string{"JSR305_MIGRATION_REPORT", "JSR305_SPECIAL_REPORT", "NULLABILITY_ANNOTATIONS", "ANNOTATIONS_PATH"} {
		if t.has(d) {
			return d
		}
	}
	// A JSR-305 annotation's own report level, which the test
	// infrastructure's markup follows but kotlinc's command line, which
	// the harness checks itself with (-kotlinc), doesn't.
	for _, f := range t.files() {
		if strings.Contains(f.text, "@UnderMigration") {
			return "@UnderMigration"
		}
		// Annotations that the test infrastructure takes from Maven, not
		// from the checkout's sources.
		for _, pkg := range []string{"io.vertx.codegen.annotations", "jakarta.annotation"} {
			if strings.Contains(f.text, "import "+pkg) {
				return pkg + " not in the checkout"
			}
		}
	}
	return ""
}

// buildForeign compiles the annotations of foreignRoots and JSR-305's in
// the checkout kotlin with javac into directories under work, and
// records them in c.foreign. Without the sources (an older checkout), it
// records nothing, and the suite's tests compile without them.
func (c *compiler) buildForeign(kotlin, work string) error {
	jsr := filepath.Join(work, "foreign", "jsr305")
	if ok, err := c.javacTree(filepath.Join(kotlin, foreignJSR305), jsr, nil); err != nil || !ok {
		return err
	}
	cp := []string{jsr}
	if c.annotationsJVM != "" {
		// And kotlin-annotations-jvm, which the configurator adds
		// (jvmAnnotationsForTests), whose @UnderMigration the test
		// annotations use.
		cp = append(cp, c.annotationsJVM)
	}
	jsrTest := filepath.Join(work, "foreign", "jsr305-test")
	if ok, err := c.javacTree(filepath.Join(kotlin, foreignJSR305Test), jsrTest, cp); err != nil {
		return err
	} else if ok {
		cp = append(cp, jsrTest)
	}
	c.foreign = map[string][]string{}
	for _, r := range foreignRoots {
		out := filepath.Join(work, "foreign", filepath.Base(r.root))
		ok, err := c.javacTree(filepath.Join(kotlin, r.root), out, cp)
		if err != nil {
			return err
		}
		if ok {
			c.foreign[r.prefix] = append([]string{out}, cp...)
		}
	}
	return nil
}

// javacTree compiles the Java sources under src, but a module-info.java,
// into out against cp, and reports whether src has sources.
func (c *compiler) javacTree(src, out string, cp []string) (bool, error) {
	var javas []string
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".java") && d.Name() != "module-info.java" {
			javas = append(javas, p)
		}
		return nil
	})
	if os.IsNotExist(err) || len(javas) == 0 {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return false, err
	}
	if err := c.compileJava(out, cp, javas); err != nil {
		return false, fmt.Errorf("%s: %v", src, err)
	}
	return true, nil
}

// foreignFor returns the class path of the annotations test t compiles
// against: those of its directory of foreignSuite, java8-annotations' for
// another test with ENABLE_FOREIGN_ANNOTATIONS, as jSpecify's and the
// JetBrains annotations that are type annotations, which its markup
// reads (j+k/jSpecifyWithVarargs.kt's @NotNull String...), or none.
func (c *compiler) foreignFor(t *test) []string {
	for _, r := range foreignRoots {
		if strings.HasPrefix(t.path, r.prefix) {
			return c.foreign[r.prefix]
		}
	}
	if t.has("ENABLE_FOREIGN_ANNOTATIONS") {
		return c.foreign[foreignSuite+"java8Tests/"]
	}
	return nil
}

package driver

import (
	"os/exec"
	"runtime"
	"slices"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/metadump"
)

// TestMetadataDump compiles testdata/metadata/ with kotlinc and kc and
// compares the Kotlin metadata both write, as bench/metadump prints it:
// the typealiases types are written as, and the annotations on types and
// type parameters, among the rest. kotlinc 2.5 compiles with
// -jvm-default=enable.
func TestMetadataDump(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	srcs := sources(t, "../../testdata/metadata")
	kotlincOut, kcOut := t.TempDir(), t.TempDir()
	if out, err := compileKotlinc(t, kotlinc, nil, append([]string{"-nowarn", "-d", kotlincOut}, srcs...)...); err != nil {
		t.Fatalf("kotlinc: %v\n%s", err, out)
	}
	if err := Compile(srcs, Options{Jobs: runtime.NumCPU(), ClassPath: []string{lib}, OutDir: kcOut, JVMDefaultCompat: true}); err != nil {
		t.Fatalf("compile: %v", err)
	}
	want, err := metadump.Dir(kotlincOut)
	if err != nil {
		t.Fatal(err)
	}
	got, err := metadump.Dir(kcOut)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range want {
		if !slices.Contains(got, l) {
			t.Errorf("only kotlinc writes:\n%s", l)
		}
	}
	for _, l := range got {
		if !slices.Contains(want, l) {
			t.Errorf("only kc writes:\n%s", l)
		}
	}
	if len(want) < 50 {
		t.Errorf("compared only %d lines", len(want))
	}
}

// TestAbbreviations checks, without kotlinc, some of the lines of
// testdata/metadata/'s metadata that TestMetadataDump compares with
// kotlinc's: a typealias's right side as written and its expansion, the
// abbreviations of a type written with typealiases at every level, one
// of the standard library's class aliases, and the annotations of types
// and type parameters.
func TestAbbreviations(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	out := t.TempDir()
	if err := Compile(sources(t, "../../testdata/metadata"), Options{Jobs: runtime.NumCPU(), ClassPath: []string{lib}, OutDir: out, JVMDefaultCompat: true}); err != nil {
		t.Fatalf("compile: %v", err)
	}
	lines, err := metadump.Dir(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"aliases/AliasesKt k=2 typealias [public final] Ids = kotlin/collections/List<typealias aliases/Id> expanded=kotlin/collections/List<kotlin/String {abbrev typealias aliases/Id}>",
		"aliases/AliasesKt k=2 fun [public final declaration] top(n: kotlin/collections/List<kotlin/String {abbrev typealias aliases/Id}>? {abbrev typealias aliases/Ids?}): kotlin/String? {abbrev typealias aliases/Id?} jvm=top(Ljava/util/List;)Ljava/lang/String;",
		"aliases/C k=1 fun [public final declaration] e(): java/lang/Exception {abbrev typealias kotlin/Exception} jvm=e()Ljava/lang/Exception;",
		"aliases/C k=1 class [public final class] <@aliases/TP Q : kotlin/String {abbrev typealias aliases/Id}> name=aliases/C companion= module= jvmflags=0",
		"aliases/C k=1 prop [public final declaration getter] p: @aliases/TA kotlin/collections/List<@aliases/TA kotlin/String> get=[public final] set=[public final] field=pLjava/util/List; getter=getP()Ljava/util/List;",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("no line\n%s", want)
		}
	}
}

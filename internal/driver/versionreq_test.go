package driver

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestVersionRequirements compiles testdata/versionreq/lib, whose
// declarations' @kotlin.internal.RequireKotlin kc writes in their
// metadata as version requirements, as kotlinc does, and then use against
// it: the requirements Kotlin 2.5 doesn't meet give the warnings that
// "// WARNING NAME" comments mark, VERSION_REQUIREMENT_DEPRECATION, and
// the errors that "// ERROR <substring>" comments do.
func TestVersionRequirements(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	dir := "../../testdata/versionreq"
	libOut := t.TempDir()
	if err := Compile([]string{filepath.Join(dir, "lib", "lib.kt")}, Options{OutDir: libOut, Jobs: 1, ClassPath: []string{lib}, ModuleName: "lib"}); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "use", "use.kt")
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for i, line := range strings.Split(string(b), "\n") {
		if m := warningComment.FindStringSubmatch(line); m != nil {
			want[fmt.Sprintf("%d:%s", i+1, m[1])] = true
		}
	}
	ws, err := CompileWarnings([]string{src}, Options{OutDir: t.TempDir(), Jobs: 1, ClassPath: []string{lib, libOut}})
	checkErrors(t, []string{src}, err)
	got := map[string]bool{}
	for _, w := range ws {
		if strings.HasPrefix(w.Name, "VERSION_REQUIREMENT_") {
			got[fmt.Sprintf("%d:%s", w.Pos.Line, w.Name)] = true
		}
	}
	for _, k := range slices.Sorted(maps.Keys(want)) {
		if !got[k] {
			t.Errorf("missing warning %s", k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(got)) {
		if !want[k] {
			t.Errorf("unexpected warning %s", k)
		}
	}
}

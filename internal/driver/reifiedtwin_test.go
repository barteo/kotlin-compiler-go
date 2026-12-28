package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestReifiedTwinCast checks that a copy of a library's object whose
// suspend member lacks a reified cast that its m$$forInline twin has, as
// kotlinc leaves the cast of a crossinline lambda's result out of the
// member, is reported: kc copies the member, which would lose the cast.
// A member with all of its twin's casts is copied.
func TestReifiedTwinCast(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	dir := t.TempDir()
	write := func(name, src string) string {
		f := filepath.Join(dir, name)
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	libSrc := write("Lib.kt", `package tw

interface S { suspend fun s(): Any? }
suspend fun one() = 1
inline fun <reified T> lost(x: Any?, crossinline f: () -> Any?): S = object : S {
    override suspend fun s(): Any? { val v = x as? T; one(); return listOf(v, f() as? T) }
}
inline fun <reified T> kept(crossinline f: () -> Any?): S = object : S {
    override suspend fun s(): Any? { one(); return f() as? T }
}
`)
	libOut := filepath.Join(dir, "lib")
	if out, err := compileKotlinc(t, kotlinc, nil, "-nowarn", "-cp", lib, "-d", libOut, libSrc); err != nil {
		t.Fatalf("kotlinc: %v\n%s", err, out)
	}
	cp := []string{libOut, lib}
	kept := write("Kept.kt", "import tw.*\n\nfun k(): S = kept<String> { 42 }\n")
	if err := Compile([]string{kept}, Options{OutDir: t.TempDir(), Jobs: 1, ClassPath: cp}); err != nil {
		t.Errorf("kept: %v", err)
	}
	lost := write("Lost.kt", "import tw.*\n\nfun l(): S = lost<String>(\"s\") { 42 }\n")
	err = Compile([]string{lost}, Options{OutDir: t.TempDir(), Jobs: 1, ClassPath: cp})
	if err == nil || !strings.Contains(err.Error(), "has a reified operation only in s$$forInline") {
		t.Errorf("lost: %v, want the cast that only s$$forInline has reported", err)
	}
}

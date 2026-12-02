package main

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/driver"
)

// buildJar compiles sources into a jar with kc, against its runtime
// library.
func buildJar(t *testing.T, jar string, cp []string, srcs ...string) {
	t.Helper()
	if err := driver.Compile(srcs, driver.Options{OutDir: jar, Runtime: true, ClassPath: cp, Jobs: 2}); err != nil {
		t.Fatal(err)
	}
}

// setManifest rewrites a jar with a manifest of its own.
func setManifest(t *testing.T, jar, manifest string) {
	t.Helper()
	zr, err := zip.OpenReader(jar)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if manifest != "" {
		w, _ := zw.Create("META-INF/MANIFEST.MF")
		io.WriteString(w, manifest)
	}
	for _, f := range zr.File {
		if f.Name == "META-INF/MANIFEST.MF" {
			continue
		}
		r, _ := f.Open()
		w, _ := zw.Create(f.Name)
		io.Copy(w, r)
		r.Close()
	}
	zr.Close()
	zw.Close()
	if err := os.WriteFile(jar, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// runCmd runs kc run with args, and returns its exit code and output.
func runCmd(args ...string) (int, string, string) {
	var stdout, stderr strings.Builder
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// TestRunJar runs jars kc builds, as java -jar does.
func TestRunJar(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) string {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	hello := filepath.Join(dir, "hello.jar")
	buildJar(t, hello, nil, "../../testdata/run/hello.kt")
	want, _ := os.ReadFile("../../testdata/run/hello.out")
	if code, out, errs := runCmd("-no-stdlib", hello); code != 0 || out != string(want) {
		t.Errorf("hello.jar: exit %d, stdout %q, stderr %q", code, out, errs)
	}

	args := filepath.Join(dir, "args.jar")
	buildJar(t, args, nil, write("args.kt", `fun main(args: Array<String>) {
    for (a in args) println("arg " + a)
}

object Second {
    @JvmStatic fun main(args: Array<String>) { println("second " + args.size) }
}
`))
	// The program's arguments follow the jar, flags among them, and --.
	if code, out, errs := runCmd("-no-stdlib", args, "a", "-b", "c d", "--", "e"); code != 0 || out != "arg a\narg -b\narg c d\narg e\n" {
		t.Errorf("args.jar: exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if code, out, errs := runCmd("-no-stdlib", "-main", "Second", args, "x"); code != 0 || out != "second 1\n" {
		t.Errorf("-main Second: exit %d, stdout %q, stderr %q", code, out, errs)
	}

	// A library in a directory with a space in its name, which the app's
	// manifest names in Class-Path, URL-encoded, after one that's missing.
	// The app sees the library's Kotlin declarations only with the
	// standard library, as with kotlinc.
	stdlib, err := classpath.FindStdlib()
	if err != nil {
		t.Skip("no kotlin-stdlib")
	}
	lib := filepath.Join(dir, "my libs", "lib.jar")
	buildJar(t, lib, []string{stdlib}, write("lib/lib.kt", "package lib\n\nfun greet(s: String) = \"hello from lib, \" + s\n"))
	app := filepath.Join(dir, "app.jar")
	buildJar(t, app, []string{lib, stdlib}, write("app/app.kt", "package app\n\nfun main() { println(lib.greet(\"app\")) }\n"))
	setManifest(t, app, "Manifest-Version: 1.0\r\nMain-Class: app.AppKt\r\nClass-Path: gone.jar my%20libs/\r\n lib.jar\r\n\r\n")
	if code, out, errs := runCmd(app); code != 0 || out != "hello from lib, app\n" {
		t.Errorf("app.jar: exit %d, stdout %q, stderr %q", code, out, errs)
	}

	// No Main-Class: java's message.
	setManifest(t, app, "Manifest-Version: 1.0\r\n\r\n")
	if code, out, errs := runCmd(app); code != 1 || out != "" || errs != "no main manifest attribute, in "+app+"\n" {
		t.Errorf("no Main-Class: exit %d, stdout %q, stderr %q", code, out, errs)
	}
	setManifest(t, app, "")
	if code, _, errs := runCmd(app); code != 1 || errs != "no main manifest attribute, in "+app+"\n" {
		t.Errorf("no manifest: exit %d, stderr %q", code, errs)
	}
	// -main runs a jar with no Main-Class.
	if code, out, errs := runCmd("-cp", lib, "-main", "app.AppKt", app); code != 0 || out != "hello from lib, app\n" {
		t.Errorf("-main app.AppKt: exit %d, stdout %q, stderr %q", code, out, errs)
	}
}

// TestRunJarJsoup runs a program kc compiled into a jar against jsoup,
// whose manifest names jsoup's jar in Class-Path.
func TestRunJarJsoup(t *testing.T) {
	stdlib, err := classpath.FindStdlib()
	if err != nil {
		t.Skip("no kotlin-stdlib")
	}
	var jsoup string
	for _, d := range filepath.SplitList(os.Getenv("KC_TEST_JARS")) {
		if p := filepath.Join(d, "jsoup-1.15.3.jar"); fileExists(p) {
			jsoup = p
		}
	}
	if jsoup == "" {
		t.Skip("jsoup-1.15.3.jar not found in KC_TEST_JARS")
	}
	dir := t.TempDir()
	data, err := os.ReadFile(jsoup)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, "lib"), 0o755)
	os.WriteFile(filepath.Join(dir, "lib", "jsoup.jar"), data, 0o644)
	app := filepath.Join(dir, "app.jar")
	buildJar(t, app, []string{jsoup, stdlib}, "../../testdata/interp_jars/jsoup.kt")
	setManifest(t, app, "Manifest-Version: 1.0\r\nMain-Class: JsoupKt\r\nClass-Path: lib/jsoup.jar\r\n\r\n")
	want, _ := os.ReadFile("../../testdata/interp_jars/jsoup.out")
	if code, out, errs := runCmd(app); code != 0 || out != string(want) {
		t.Errorf("exit %d, stderr %q\nstdout:\n%s\nwant:\n%s", code, errs, out, want)
	}
}

// TestRunKotlincJar runs a fat jar kotlinc builds, of bytecode compiled
// against the JDK with the Kotlin standard library in it.
func TestRunKotlincJar(t *testing.T) {
	kotlinc := filepath.Join(os.Getenv("KOTLIN_HOME"), "bin", "kotlinc")
	if os.Getenv("KOTLIN_HOME") == "" || !fileExists(kotlinc) {
		t.Skip("no kotlinc in KOTLIN_HOME")
	}
	if _, err := exec.LookPath("java"); err != nil {
		t.Skip("no java")
	}
	if testing.Short() {
		t.Skip("-short")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "k.kt")
	os.WriteFile(src, []byte(`fun main(args: Array<String>) {
    val m = sortedMapOf("b" to 2, "a" to 1)
    println(m.entries.joinToString { "${it.key}=${it.value}" } + " " + args.toList())
}
`), 0o644)
	jar := filepath.Join(dir, "k.jar")
	cmd := exec.Command(kotlinc, src, "-include-runtime", "-d", jar)
	cmd.Env = append(os.Environ(), "JAVA_TOOL_OPTIONS=", "_JAVA_OPTIONS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("kotlinc: %v\n%s", err, out)
	}
	// -no-stdlib: the jar has it.
	if code, out, errs := runCmd("-no-stdlib", jar, "x"); code != 0 || out != "a=1, b=2 [x]\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errs)
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// TestRunEmbeddedStdlib runs programs with the standard library that a
// kc built with -tags kc_embed_stdlib carries, with no KOTLIN_HOME and
// no kotlinc on PATH.
func TestRunEmbeddedStdlib(t *testing.T) {
	if _, ok := classpath.Embedded("kotlin-stdlib.jar"); !ok {
		t.Skip("built without kc_embed_stdlib")
	}
	t.Setenv("KOTLIN_HOME", "")
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	src := filepath.Join(dir, "main.kt")
	os.WriteFile(src, []byte(`fun main(args: Array<String>) {
    val xs = listOf(3, 1, 2).sorted()
    println(xs.joinToString("-") + " " + mapOf("a" to 1) + " " + args.toList())
}
`), 0o644)
	const want = "1-2-3 {a=1} [x]\n"
	code, out, errs := runCmd("-time", src, "--", "x")
	if code != 0 || out != want {
		t.Errorf("kc run main.kt: exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if !strings.Contains(errs, "stdlib   embedded ") {
		t.Errorf("kc run -time doesn't say it used the embedded standard library:\n%s", errs)
	}
	jar := filepath.Join(dir, "main.jar")
	buildJar(t, jar, []string{classpath.EmbeddedStdlib}, src)
	code, out, errs = runCmd("-time", jar, "x")
	if code != 0 || out != want || !strings.Contains(errs, "stdlib   embedded ") {
		t.Errorf("kc run main.jar: exit %d, stdout %q, stderr %q", code, out, errs)
	}
}

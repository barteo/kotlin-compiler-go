package vm

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// TestJrtFileSystem opens a JDK's jrt:/ file system the way IntelliJ's
// CoreJrtFileSystem does, FileSystems.newFileSystem(jrt:/, {java.home}),
// and reads it through Path and Files. It needs a JDK image: JAVA_HOME's,
// or the one in /usr/lib/jvm.
func TestJrtFileSystem(t *testing.T) {
	home := os.Getenv("JAVA_HOME")
	if _, err := os.Stat(filepath.Join(home, "lib", "modules")); home == "" || err != nil {
		home = "/usr/lib/jvm/java-21-openjdk-amd64"
	}
	r, err := classpath.OpenJRT(home)
	if err != nil {
		t.Skipf("no JDK image: %v", err)
	}
	defer r.Close()
	const (
		obj  = "/modules/java.base/java/lang/Object.class"
		lang = "/modules/java.base/java/lang"
	)
	_, size, _ := r.Stat(obj)
	names, _ := r.List(lang)

	const (
		path = "Ljava/nio/file/Path;"
		fs   = "Ljava/nio/file/FileSystem;"
		str  = "Ljava/lang/String;"
		out  = "Ljava/io/PrintStream;"
	)
	c := cf.NewClass(cf.AccPublic|cf.AccSuper, "Main", "java/lang/Object")
	code := c.NewMethod(cf.AccPublic|cf.AccStatic, "main", "([Ljava/lang/String;)V")
	code.AllocLocal("[Ljava/lang/String;")
	code.Sconst("jrt:/")
	code.Invoke(cf.INVOKESTATIC, "java/net/URI", "create", "("+str+")Ljava/net/URI;")
	code.Sconst("java.home")
	code.Sconst(home)
	code.Invoke(cf.INVOKESTATIC, "java/util/Collections", "singletonMap", "(Ljava/lang/Object;Ljava/lang/Object;)Ljava/util/Map;")
	code.Invoke(cf.INVOKESTATIC, "java/nio/file/FileSystems", "newFileSystem", "(Ljava/net/URI;Ljava/util/Map;)"+fs)
	fsl := code.AllocLocal(fs)
	code.Local(cf.ASTORE, fsl)
	getPath := func(p string) {
		code.Local(cf.ALOAD, fsl)
		code.Sconst(p)
		code.Iconst(0)
		code.ANewArray("java/lang/String")
		code.Invoke(cf.INVOKEVIRTUAL, "java/nio/file/FileSystem", "getPath", "("+str+"[Ljava/lang/String;)"+path)
	}
	println := func(desc string, push func()) {
		code.FieldInsn(cf.GETSTATIC, "java/lang/System", "out", out)
		push()
		code.Invoke(cf.INVOKEVIRTUAL, "java/io/PrintStream", "println", "("+desc+")V")
	}
	files := func(name, desc string, p string, opts bool) func() {
		return func() {
			getPath(p)
			if opts {
				code.Iconst(0)
				code.ANewArray("java/nio/file/LinkOption")
			}
			code.Invoke(cf.INVOKESTATIC, "java/nio/file/Files", name, desc)
		}
	}
	const linkOpts = "[Ljava/nio/file/LinkOption;"
	println("Z", files("exists", "("+path+linkOpts+")Z", obj, true))
	println("Z", files("isDirectory", "("+path+linkOpts+")Z", lang, true))
	println("Z", files("isDirectory", "("+path+linkOpts+")Z", "/packages/java.lang/java.base", true))
	println("Z", files("isRegularFile", "("+path+linkOpts+")Z", obj, true))
	println("Z", files("exists", "("+path+linkOpts+")Z", "/modules/java.base/no/Such.class", true))
	println("J", files("size", "("+path+")J", obj, false))
	println("I", func() {
		files("readAllBytes", "("+path+")[B", obj, false)()
		code.Op(cf.ARRAYLENGTH)
	})
	println("J", func() {
		files("list", "("+path+")Ljava/util/stream/Stream;", lang, false)()
		code.InvokeInterface("java/util/stream/Stream", "count", "()J")
	})
	println("Ljava/lang/Object;", func() {
		getPath(obj)
		code.InvokeInterface("java/nio/file/Path", "getFileName", "()"+path)
	})
	println("Ljava/lang/Object;", func() {
		getPath(obj)
		code.InvokeInterface("java/nio/file/Path", "toUri", "()Ljava/net/URI;")
	})
	println("Ljava/lang/Object;", func() {
		getPath(obj)
		code.InvokeInterface("java/nio/file/Path", "getParent", "()"+path)
	})
	// A missing file: NoSuchFileException.
	println("I", func() {
		files("readAllBytes", "("+path+")[B", "/modules/java.base/no/Such.class", false)()
		code.Op(cf.ARRAYLENGTH)
	})
	code.Op(cf.RETURN)
	if err := code.Err(); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr strings.Builder
	m, err := New(Config{Classes: map[string][]byte{"Main": c.Bytes()}, Stdout: &stdout, Stderr: &stderr})
	if err != nil {
		t.Fatal(err)
	}
	if code := m.RunMain("Main", nil); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	want := fmt.Sprintf("true\ntrue\ntrue\ntrue\nfalse\n%d\n%d\n%d\nObject.class\njrt:/java.base/java/lang/Object.class\n%s\n", size, size, len(names), lang)
	if stdout.String() != want {
		t.Errorf("stdout %q, want %q; stderr:\n%s", stdout.String(), want, stderr.String())
	}
	if want := "java.nio.file.NoSuchFileException: /modules/java.base/no/Such.class"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr %q doesn't contain %q", stderr.String(), want)
	}
}

// TestRuntimeHome checks java.home under kc run, which has no JDK: it's
// classpath.RuntimeHome, and a jrt:/ file system for it is the running
// VM's, which kc run doesn't have.
func TestRuntimeHome(t *testing.T) {
	const str = "Ljava/lang/String;"
	c := cf.NewClass(cf.AccPublic|cf.AccSuper, "Main", "java/lang/Object")
	code := c.NewMethod(cf.AccPublic|cf.AccStatic, "main", "([Ljava/lang/String;)V")
	code.AllocLocal("[Ljava/lang/String;")
	code.FieldInsn(cf.GETSTATIC, "java/lang/System", "out", "Ljava/io/PrintStream;")
	code.Sconst("java.home")
	code.Invoke(cf.INVOKESTATIC, "java/lang/System", "getProperty", "("+str+")"+str)
	code.Invoke(cf.INVOKEVIRTUAL, "java/io/PrintStream", "println", "("+str+")V")
	code.Sconst("jrt:/")
	code.Invoke(cf.INVOKESTATIC, "java/net/URI", "create", "("+str+")Ljava/net/URI;")
	code.Sconst("java.home")
	code.Sconst("java.home")
	code.Invoke(cf.INVOKESTATIC, "java/lang/System", "getProperty", "("+str+")"+str)
	code.Invoke(cf.INVOKESTATIC, "java/util/Collections", "singletonMap", "(Ljava/lang/Object;Ljava/lang/Object;)Ljava/util/Map;")
	code.Invoke(cf.INVOKESTATIC, "java/nio/file/FileSystems", "newFileSystem", "(Ljava/net/URI;Ljava/util/Map;)Ljava/nio/file/FileSystem;")
	code.Op(cf.POP)
	code.Op(cf.RETURN)
	if err := code.Err(); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	m, err := New(Config{Classes: map[string][]byte{"Main": c.Bytes()}, Stdout: &stdout, Stderr: &stderr})
	if err != nil {
		t.Fatal(err)
	}
	if code := m.RunMain("Main", nil); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if want := classpath.RuntimeHome + "\n"; stdout.String() != want {
		t.Errorf("stdout %q, want %q", stdout.String(), want)
	}
	if want := "java.nio.file.ProviderNotFoundException"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr %q doesn't contain %q", stderr.String(), want)
	}
}

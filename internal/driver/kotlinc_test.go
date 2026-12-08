package driver

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The tests that compare kc with kotlinc spend most of their time in
// kotlinc's JVM, compiling the same reference programs run after run.
// compileKotlinc keeps what kotlinc writes in a cache on disk, keyed by
// everything that decides it: the kotlinc and the JRE it runs on (as
// kotlinc -version reports them), the environment the test sets for it,
// and the arguments, where each file or directory an argument names (a
// source, a jar or a class directory of kc's that kotlinc compiles
// against) stands for its contents. A test that changes kc's classes, a
// source or a flag compiles again; one that changes none of them copies
// the classes kotlinc wrote last time. In one run, two tests that compile
// a program alike compile it once.
//
// KC_KOTLINC_CACHE sets the cache's directory, by default kc/kotlinc in
// the user's cache directory; KC_KOTLINC_CACHE=off runs kotlinc every
// time. Entries are small and never expire: delete the directory to
// reclaim them.

// kotlincCacheFormat changes when the layout of an entry or its key does,
// so that older entries aren't read.
const kotlincCacheFormat = "1"

var (
	kotlincIDs   sync.Map // bin → func() (string, error)
	kotlincLocks sync.Map // key → *sync.Mutex
	bigFileSums  sync.Map // bigFile → string
)

// kotlincCacheDir returns the cache's directory, or "" if kotlinc's
// output isn't cached.
func kotlincCacheDir() string {
	switch d := os.Getenv("KC_KOTLINC_CACHE"); d {
	case "off", "0", "false":
		return ""
	case "":
		base, err := os.UserCacheDir()
		if err != nil {
			return ""
		}
		return filepath.Join(base, "kc", "kotlinc")
	default:
		return d
	}
}

// kotlincEnv is the environment kotlinc runs in: the test's, without the
// JVM's notes of JAVA_TOOL_OPTIONS and _JAVA_OPTIONS, which would read as
// kotlinc's diagnostics, and with the variables of overrides.
func kotlincEnv(overrides []string) []string {
	env := slices.DeleteFunc(os.Environ(), func(e string) bool {
		return strings.HasPrefix(e, "JAVA_TOOL_OPTIONS=") || strings.HasPrefix(e, "_JAVA_OPTIONS=")
	})
	return append(env, overrides...)
}

// kotlincID identifies the kotlinc at bin: its path and what kotlinc
// -version prints, its version and its JRE's, run once per process.
func kotlincID(bin string) (string, error) {
	f, _ := kotlincIDs.LoadOrStore(bin, sync.OnceValues(func() (string, error) {
		real, err := filepath.EvalSymlinks(bin)
		if err != nil {
			return "", err
		}
		cmd := exec.Command(bin, "-version")
		cmd.Env = kotlincEnv(nil)
		v, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("%s -version: %v\n%s", bin, err, v)
		}
		id := real + "\n" + string(v)
		// A distribution's compiler, whose version a build of its own
		// may share.
		if fi, err := os.Stat(filepath.Join(filepath.Dir(filepath.Dir(real)), "lib", "kotlin-compiler.jar")); err == nil {
			id += fmt.Sprintf("kotlin-compiler.jar %d\n", fi.Size())
		}
		return id, nil
	}))
	return f.(func() (string, error))()
}

// compileKotlinc runs the kotlinc at bin with args, one of which is -d and
// the directory kotlinc writes, in the environment of kotlincEnv(env), and
// returns what kotlinc printed, as exec.Cmd.CombinedOutput does. kotlinc's
// classes and output come from the cache when they are there, and go to it
// when kotlinc succeeds.
func compileKotlinc(t testing.TB, bin string, env []string, args ...string) ([]byte, error) {
	t.Helper()
	run := func() ([]byte, error) {
		cmd := exec.Command(bin, args...)
		cmd.Env = kotlincEnv(env)
		return cmd.CombinedOutput()
	}
	dir := kotlincCacheDir()
	if dir == "" {
		return run()
	}
	key, out, err := kotlincKey(bin, env, args)
	if err != nil {
		t.Logf("kotlinc's output isn't cached: %v", err)
		return run()
	}
	if out == "" {
		return run()
	}
	if es, err := os.ReadDir(out); err == nil && len(es) > 0 {
		return run() // the cache has kotlinc's classes alone
	}
	l, _ := kotlincLocks.LoadOrStore(key, new(sync.Mutex))
	mu := l.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	entry := filepath.Join(dir, key[:2], key)
	if b, err := os.ReadFile(filepath.Join(entry, "output")); err == nil {
		if err := os.CopyFS(out, os.DirFS(filepath.Join(entry, "classes"))); err == nil {
			return b, nil
		}
		// A damaged entry: compile again, into an empty directory.
		if err := os.RemoveAll(out); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return nil, err
		}
	}
	b, err := run()
	if err != nil {
		return b, err
	}
	if err := storeKotlinc(dir, entry, out, b); err != nil {
		t.Logf("caching kotlinc's output: %v", err)
	}
	return b, nil
}

// storeKotlinc adds what kotlinc wrote to out and printed, b, to the cache
// in dir as entry, unless another test or process has added it.
func storeKotlinc(dir, entry, out string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(entry), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, "tmp-")
	if err != nil {
		return err
	}
	if err := os.CopyFS(filepath.Join(tmp, "classes"), os.DirFS(out)); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, "output"), b, 0o644); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, entry); err != nil {
		os.RemoveAll(tmp)
		if _, statErr := os.Stat(filepath.Join(entry, "output")); statErr == nil {
			return nil // stored first by another process
		}
		return err
	}
	return nil
}

// kotlincKey returns the cache key of a kotlinc run and the directory it
// writes, the argument of -d ("" if there is none). An argument, or the
// value of one such as -Xplugin=<jar>, is a list of paths: each that names
// a file or directory is keyed by its contents (and a file by its base
// name, which names its classes), not by where it is, so that the
// temporary directories of tests key alike.
func kotlincKey(bin string, env, args []string) (key, out string, err error) {
	id, err := kotlincID(bin)
	if err != nil {
		return "", "", err
	}
	h := sha256.New()
	fmt.Fprintf(h, "kc kotlinc cache %s\n%s\n", kotlincCacheFormat, id)
	for _, e := range env {
		fmt.Fprintf(h, "env %q\n", e)
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-d" && i+1 < len(args) {
			out = args[i+1]
			i++
			io.WriteString(h, "arg -d\n")
			continue
		}
		io.WriteString(h, "arg ")
		value := a
		if strings.HasPrefix(a, "-") {
			if j := strings.IndexByte(a, '='); j >= 0 {
				io.WriteString(h, a[:j+1])
				value = a[j+1:]
			} else {
				value = ""
				io.WriteString(h, a)
			}
		}
		if value != "" {
			for k, p := range filepath.SplitList(value) {
				if k > 0 {
					io.WriteString(h, "|")
				}
				if err := keyPath(h, p); err != nil {
					return "", "", err
				}
			}
		}
		io.WriteString(h, "\n")
	}
	return hex.EncodeToString(h.Sum(nil)), out, nil
}

// keyPath writes to h the contents of the file or directory at p, or p
// itself if there is none.
func keyPath(h hash.Hash, p string) error {
	fi, err := os.Stat(p)
	if err != nil || p == "" {
		fmt.Fprintf(h, "%q", p)
		return nil
	}
	if !fi.IsDir() {
		sum, err := fileSum(p, fi)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "file(%q %s)", filepath.Base(p), sum)
		return nil
	}
	io.WriteString(h, "dir(")
	err = filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		sum, err := fileSum(q, fi)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(p, q)
		fmt.Fprintf(h, "%q %s ", filepath.ToSlash(rel), sum)
		return nil
	})
	io.WriteString(h, ")")
	return err
}

// bigFile is a file whose sum is computed once per process, a jar, as
// long as its size and time of modification stay.
type bigFile struct {
	path  string
	size  int64
	mtime time.Time
}

func fileSum(p string, fi fs.FileInfo) (string, error) {
	const big = 64 << 10
	var k bigFile
	if fi.Size() >= big {
		k = bigFile{p, fi.Size(), fi.ModTime()}
		if s, ok := bigFileSums.Load(k); ok {
			return s.(string), nil
		}
	}
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	s := hex.EncodeToString(h.Sum(nil))
	if fi.Size() >= big {
		bigFileSums.Store(k, s)
	}
	return s, nil
}

// TestKotlincCache runs a stand-in kotlinc, a script that counts its runs,
// through compileKotlinc: a second run of the same sources and flags, from
// other directories, copies the first's classes; one of other sources, of
// other flags, of another environment or that fails runs it again.
func TestKotlincCache(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not found on PATH")
	}
	t.Setenv("KC_KOTLINC_CACHE", t.TempDir())
	runs := filepath.Join(t.TempDir(), "runs")
	bin := filepath.Join(t.TempDir(), "kotlinc")
	// It writes A.class, holding its sources and flags, to the directory
	// of -d, and fails for a source named bad.kt.
	script := `#!/bin/sh
[ "$1" = -version ] && { echo "info: kotlinc-jvm 0.0.0"; exit 0; }
echo run >> '` + runs + `'
out=; all="$*"
while [ $# -gt 0 ]; do
	case $1 in
	-d) out=$2; shift ;;
	*bad.kt) echo "bad.kt: error"; exit 1 ;;
	esac
	shift
done
mkdir -p "$out/p" && echo "$all $JAVA_OPTS" > "$out/p/A.class"
echo "warning: compiled"
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	src := func(name, text string) string {
		p := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	count := func() int {
		b, _ := os.ReadFile(runs)
		return strings.Count(string(b), "run")
	}
	compile := func(env []string, args ...string) (string, string) {
		t.Helper()
		out := t.TempDir()
		b, err := compileKotlinc(t, bin, env, append([]string{"-d", out}, args...)...)
		if err != nil {
			t.Fatalf("%v\n%s", err, b)
		}
		class, err := os.ReadFile(filepath.Join(out, "p", "A.class"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b), string(class)
	}
	a := src("a.kt", "fun a() = 1")
	out1, class1 := compile(nil, "-nowarn", a)
	out2, class2 := compile(nil, "-nowarn", src("a.kt", "fun a() = 1"))
	if n := count(); n != 1 {
		t.Errorf("kotlinc ran %d times for the same source in two directories, want 1", n)
	}
	if out1 != out2 || class1 != class2 {
		t.Errorf("cached run printed %q and wrote %q, want %q and %q", out2, class2, out1, class1)
	}
	compile(nil, "-nowarn", src("a.kt", "fun a() = 2"))
	if n := count(); n != 2 {
		t.Errorf("kotlinc ran %d times after the source changed, want 2", n)
	}
	compile(nil, "-nowarn", src("b.kt", "fun a() = 1"))
	if n := count(); n != 3 {
		t.Errorf("kotlinc ran %d times after the source's name changed, want 3", n)
	}
	compile(nil, "-jvm-target", "17", a)
	if n := count(); n != 4 {
		t.Errorf("kotlinc ran %d times after the flags changed, want 4", n)
	}
	if _, class := compile([]string{"JAVA_OPTS=-ea"}, "-nowarn", a); !strings.Contains(class, "-ea") {
		t.Errorf("kotlinc's environment didn't have JAVA_OPTS=-ea: %q", class)
	}
	if n := count(); n != 5 {
		t.Errorf("kotlinc ran %d times after the environment changed, want 5", n)
	}
	bad := src("bad.kt", "")
	for range 2 {
		if _, err := compileKotlinc(t, bin, nil, "-d", t.TempDir(), bad); err == nil {
			t.Error("a failing kotlinc succeeded")
		}
	}
	if n := count(); n != 7 {
		t.Errorf("kotlinc ran %d times after failing twice, want 7: a failure is cached", n)
	}
	t.Setenv("KC_KOTLINC_CACHE", "off")
	compile(nil, "-nowarn", a)
	if n := count(); n != 8 {
		t.Errorf("kotlinc ran %d times with KC_KOTLINC_CACHE=off, want 8", n)
	}
}

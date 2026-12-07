package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// contractLib declares a function or accessor with each kind of contract
// effect that Kotlin 2.3 turned on: cond implies returnsNotNull()
// (ConditionImpliesReturnsContracts), cond holdsIn lambda
// (HoldsInContracts), conditions p !is T, and contracts of
// property accessors (AllowContractsOnPropertyAccessors), a getter's of
// an extension and of a context parameter, and a setter's, and a
// disjunction a contract implies, with a conjunction among its
// alternatives.
const contractLib = `@file:OptIn(ExperimentalContracts::class, ExperimentalExtendedContracts::class)
package lib

import kotlin.contracts.*

fun decode(e: String?): String? {
    contract { (e != null) implies returnsNotNull() }
    return e
}

fun notNumber(e: Any): String? {
    contract { (e !is Number) implies returnsNotNull() }
    return if (e is Number) null else e.toString()
}

inline fun <R> runIf(c: Boolean, block: () -> R): R? {
    contract { c holdsIn block }
    return if (c) block() else null
}

inline fun runIfBoth(a: Any?, b: Boolean, block: () -> Unit) {
    contract { (a is String && !b) holdsIn block }
    if (a is String && !b) block()
}

inline fun Boolean.trueIn(block: () -> Unit) {
    contract { this@trueIn holdsIn block }
    if (this) block()
}

fun isNotString(x: Any): Boolean {
    contract {
        returns(true) implies (x !is String)
        returns(false) implies (x is String)
    }
    return x !is String
}

val String?.present: Boolean
    get() {
        contract { returns(true) implies (this@present != null) }
        return this != null
    }

sealed class Status {
    class Ok : Status()
    class Error(val message: String) : Status()
}

context(s: Status)
val isError: Boolean
    get() {
        contract { returns(true) implies (s is Status.Error) }
        return s is Status.Error
    }

var Any?.text: String?
    get() = null
    set(v) {
        contract { returns() implies (v != null) }
    }

interface Shape { fun area(): Int }
class Square(val side: Int) : Shape { override fun area() = side * side }
class Circle(val r: Int) : Shape { override fun area() = 3 * r * r }

fun isShape(x: Any?): Boolean {
    contract { returns(true) implies (x is Square || x is Circle) }
    return x is Square || x is Circle
}

fun isNamedShape(x: Any?, name: String?): Boolean {
    contract { returns(true) implies ((x is Square && name != null) || x is Circle) }
    return x is Square && name != null || x is Circle
}
`

// contractApp compiles only if the contracts of contractLib are read.
const contractApp = `import lib.*

context(s: Status)
fun message() = if (isError) s.message else "ok"

fun main() {
    println(decode("x").length)
    println(notNumber("ab").length)
    val a: Any = "abc"
    println(runIf(a is String) { a.length })
    val n: Any? = "q"
    runIfBoth(n, false) { println(n.length) }
    (a is String).trueIn { println(a.length) }
    if (!isNotString(a)) println(a.length)
    val t: String? = "t"
    if (t.present) println(t.length)
    val v: String? = "v"
    val o: Any? = null
    o.text = v
    println(v.length)
    with(Status.Error("e") as Status) { println(message()) }
    val sq: Any? = Square(2)
    if (isShape(sq)) println(sq.area())
    val ci: Any? = Circle(1)
    if (isNamedShape(ci, null)) println(ci.area())
}
`

// TestContractMetadata compiles contractLib by kc and by kotlinc, and
// contractApp against each, by kc and by kotlinc: each must read the
// other's contracts, of the new kinds, as its own.
func TestContractMetadata(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java not found on PATH")
	}
	tmp := t.TempDir()
	write := func(name, src string) string {
		path := filepath.Join(tmp, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	libSrc, app := write("lib.kt", contractLib), write("main.kt", contractApp)
	env := slices.DeleteFunc(os.Environ(), func(e string) bool {
		return strings.HasPrefix(e, "JAVA_TOOL_OPTIONS=") || strings.HasPrefix(e, "_JAVA_OPTIONS=")
	})
	run := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", filepath.Base(name), args, err, out)
		}
		return string(out)
	}
	libKc, libK := filepath.Join(tmp, "libkc"), filepath.Join(tmp, "libk")
	if err := Compile([]string{libSrc}, Options{OutDir: libKc, Jobs: runtime.NumCPU(), ClassPath: []string{lib}, ModuleName: "lib"}); err != nil {
		t.Fatalf("kc: %v", err)
	}
	if out, err := compileKotlinc(t, kotlinc, nil, "-nowarn", "-module-name", "lib", "-d", libK, libSrc); err != nil {
		t.Fatalf("kotlinc: %v\n%s", err, out)
	}
	const want = "1\n2\n3\n1\n3\n3\n1\n1\ne\n4\n3\n"
	for _, c := range []struct{ name, lib string }{{"kc's", libKc}, {"kotlinc's", libK}} {
		out := filepath.Join(tmp, "app-kc-"+filepath.Base(c.lib))
		if err := Compile([]string{app}, Options{OutDir: out, Jobs: 1, ClassPath: []string{lib, c.lib}}); err != nil {
			t.Errorf("kc against %s library: %v", c.name, err)
			continue
		}
		if got := run(java, "-cp", strings.Join([]string{out, c.lib, lib}, string(os.PathListSeparator)), "MainKt"); got != want {
			t.Errorf("kc's program against %s library printed %q, want %q", c.name, got, want)
		}
	}
	out := filepath.Join(tmp, "app-k")
	if b, err := compileKotlinc(t, kotlinc, nil, "-nowarn", "-cp", libKc, "-d", out, app); err != nil {
		t.Fatalf("kotlinc: %v\n%s", err, b)
	}
	if got := run(java, "-cp", strings.Join([]string{out, libKc, lib}, string(os.PathListSeparator)), "MainKt"); got != want {
		t.Errorf("kotlinc's program against kc's library printed %q, want %q", got, want)
	}
}

package check

import (
	"strings"
	"testing"
)

// TestUnsupportedFeatures checks the errors of the uses of language
// features off by default in Kotlin 2.5 against kotlinc 2.5.0's.
func TestUnsupportedFeatures(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"EqualityBound needs StrictEquals", `
abstract class A {
    override fun equals(@EqualityBound(A::class) other: Any?): Boolean = true
    open class B {
        override fun equals(@EqualityBound(B::class) other: Any?): Boolean = true
    }
    inner class C : B() {
        override operator fun equals(@EqualityBound(B::class) other: Any?): Boolean = true
    }
}
fun local() {
    val d = object : A() {
        override fun equals(@EqualityBound(A::class) other: Any?): Boolean = true
    }
    class E {
        override operator fun equals(@EqualityBound(E::class) other: Any?): Boolean = true
    }
}
`, []string{"13:UNSUPPORTED_FEATURE", "16:UNSUPPORTED_FEATURE", "3:UNSUPPORTED_FEATURE", "5:UNSUPPORTED_FEATURE", "8:UNSUPPORTED_FEATURE"}},
		{"EqualityBound elsewhere than on equals", `
fun f(@EqualityBound(G::class) x: Any?) {}
class G {
    fun equals(@EqualityBound(G::class) other: G?): Boolean = true
    fun other(@EqualityBound(G::class) other: Any?): Boolean = true
}
`, []string{"2:UNSUPPORTED", "4:UNSUPPORTED", "5:UNSUPPORTED"}},
		{"references to synthetic Java properties", `
import kotlin.reflect.KProperty1
class MyThread : Thread() {
    fun refs() = listOf(::name, this::name)
}
class MyEx : RuntimeException() {
    val m = ::message
}
val r = Thread::getName
val s = Thread::name
val t = Thread::isDaemon
val u = java.util.ArrayList<String>::size
val v = Thread()::name
val w: Thread.() -> String = Thread::name
val x: KProperty1<Thread, String> = Thread::name
val y = RuntimeException::message
val z = Exception()::cause
val e1 = Thread.State.NEW::name
val e2 = java.util.concurrent.TimeUnit::ordinal
val s1 = StringBuilder::length
val c1 = java.util.Calendar::time
val dl by Thread()::name
fun g() {
    val d by Thread()::name
    listOf(Thread()).map(Thread::name)
    listOf(Thread()).map { it.name }
}
`, []string{"10:UNSUPPORTED_FEATURE", "13:UNSUPPORTED_FEATURE", "14:UNSUPPORTED_FEATURE", "15:UNSUPPORTED_FEATURE", "21:UNSUPPORTED_FEATURE", "25:UNSUPPORTED_FEATURE", "4:UNSUPPORTED_FEATURE", "4:UNSUPPORTED_FEATURE"}},
		{"explicit context arguments need ExplicitContextArguments", `
class A
class B
context(a: A) fun needsA() {}
context(a: A, b: B) fun needsBoth() {}
fun explicit() {
    needsA(a = A())
    needsBoth(a = A(), b = B())
    context(A()) { needsA(a = A()) }
    needsA(c = A())
}
`, []string{"10:NAMED_PARAMETER_NOT_FOUND", "7:NO_CONTEXT_ARGUMENT", "7:UNSUPPORTED_FEATURE", "8:NO_CONTEXT_ARGUMENT", "8:NO_CONTEXT_ARGUMENT", "8:UNSUPPORTED_FEATURE", "8:UNSUPPORTED_FEATURE", "9:UNSUPPORTED_FEATURE"}},
		{"companion extensions need CompanionExtensions", `
class C
companion fun C.foo() = 1
companion val C.bar = 1
fun use(c: C) = c.foo() + c.bar
`, []string{"3:UNSUPPORTED_FEATURE", "3:WRONG_MODIFIER_CONTAINING_DECLARATION", "4:UNSUPPORTED_FEATURE", "4:WRONG_MODIFIER_CONTAINING_DECLARATION", "5:UNRESOLVED_REFERENCE", "5:UNRESOLVED_REFERENCE"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkErrorNames(t, tc.src); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}

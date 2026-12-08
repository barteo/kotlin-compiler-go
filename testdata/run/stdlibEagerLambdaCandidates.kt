// kotlinc: -XXLanguage:+EagerLambdaAnalysis
// With EagerLambdaAnalysis: an extension property's receiver type must take
// a lambda receiver's, and an extension function's that doesn't gives way
// to an extension property invoked; a value SAM-converted to a Java
// interface loses to a generic function type; a reference to this's
// members, not a top-level function's, constrains a lambda's input type;
// String's members are an implicit receiver's; and a lambda's result
// chooses between a class's constructor and a function of its name.
import java.util.function.Supplier
import kotlin.reflect.KFunction0

val (() -> String).recvProp: Int
    get() = 1

val (() -> Unit).recvProp: String
    get() = "unit"

val (() -> String).propOrFun: () -> Int
    get() = { 3 }

fun (() -> Unit).propOrFun(): String = "fun"

fun foo(r: Runnable): String = "runnable"
fun <T> foo(s: Supplier<T>): String = "supplier"
fun <T> foo(action: () -> T): String = "function"

class Inv<P>(x: P)

fun bar(): Inv<KFunction0<Int>> = Inv(::bar2)
fun bar2(): Int = 1
fun bar2(x: Int): Int = x

@JvmName("debounce1")
fun <K, L : Inv<out M>, M> K.debounce(cr1: M, cr2: (L) -> K, cr3: () -> L, fn: (K) -> Int): K = this

@JvmName("debounce2")
fun <K, L : Inv<out M>, M> K.debounce(cr1: M, cr2: (L) -> K, cr3: () -> L, fn: (K) -> String): K = this

fun ref(x: Inv<KFunction0<Int>>): Int = 1

class A {
    fun ref(x: Inv<KFunction0<Int?>>): Number = 2
    @JvmName("ref2")
    fun ref(x: Inv<KFunction0<Int>>): Number = 3

    fun main(i: Int): Number {
        val n = i.debounce(::bar2, ::ref, ::bar) { value -> 0 }
        return n
    }
}

class Made {
    constructor(block: () -> Unit)
    override fun toString() = "Made"
}

fun Made(block: () -> String): String = "function"

fun <T, R> myWith(receiver: T, f: T.() -> R): R = receiver.f()
fun <T> myWith(receiver: T, f: T.() -> Unit): Unit = receiver.f()

fun main() {
    val a: Int = { "" }.recvProp
    val b: String = with({ Unit }) { recvProp }
    println("$a $b")
    val c: Int = { "" }.propOrFun()
    val d: Int = with({ "" }) { propOrFun() }
    val e: String = { Unit }.propOrFun()
    println("$c $d $e")
    val f: () -> Unit = {}
    println(foo(f))
    println(A().main(7))
    println(myWith("abc") { subSequence(0, 2) }.length)
    val m: Made = Made { Unit }
    val s: String = Made { "" }
    println("$m $s")
}

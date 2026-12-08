// kotlinc: -XXLanguage:+EagerLambdaAnalysis
// With EagerLambdaAnalysis, a lambda is checked before the most specific
// candidate is chosen, without an expected result: the candidates its
// result doesn't fit are dropped, and those that coerce it to Unit give
// way to the others.

@JvmName("pickUnit")
fun pick(block: () -> Unit): Int = 1
fun pick(block: () -> String): String = "s"

fun two(a: () -> Int, b: () -> Unit): Int = 1
@JvmName("twoString")
fun two(a: () -> Int, b: () -> String): String = "s"

@JvmName("numLong")
fun num(f: () -> Long): String = "l"
fun num(f: () -> Int): Int = 1

@JvmName("nestedString")
fun nested(block: () -> (() -> String)): String = "s"
fun nested(block: () -> (() -> Unit)): Int = 1

class Inv<T>(val x: T)

fun <T> Inv<out T>.debounce(f: (T) -> Int): Inv<T> = Inv(x)
@JvmName("debounceString")
fun <T> Inv<out T>.debounce(f: (T) -> String): Inv<T> = Inv(x)

fun takeInv(x: Inv<Int>) {}

// K2 leaves this(...) and super(...) alone: they aren't function calls.
open class Base(val a: () -> Unit) {
    constructor(b: suspend () -> String) : this({}) // ERROR ambiguous call
}

class Derived : Base {
    constructor() : super({ Unit }) // ERROR ambiguous call
}

fun test(inv: Inv<Int>) {
    val a: String = pick { "" }
    val b: Int = pick { Unit }
    val c: Int = pick { 1 }
    pick { TODO() } // ERROR ambiguous call
    val d: String = two({ 1 }, { "" })
    val e: Int = two({ 1 }, { Unit })
    val f: Int = num { 1 }
    val g: String = num { 1L }
    val h: String = nested { { "" } }
    val i: Int = nested { { Unit } }
    val j: Inv<Int> = inv.debounce { 1 }
    takeInv(inv.debounce { 2 }) // ERROR ambiguous call
}

val (() -> String).recvProp: Int
    get() = 1

val (() -> Unit).recvProp: String
    get() = "2"

val (() -> Int).withInvoke: (Int) -> String
    get() = { "" }

// An extension property's receiver type must take the lambda's type: none
// may for { 8 }, and two for { TODO() }, neither more specific.
fun testRecvProps() {
    { 8 }.recvProp // ERROR none of the 2 candidates
    { TODO() }.recvProp // ERROR overload resolution ambiguity
    { 8 }.withInvoke("") // ERROR type mismatch
}

@JvmName("spreadUnit")
fun spread(vararg blocks: () -> Unit) = 1
fun spread(vararg blocks: () -> String) = "s"

class Made {
    constructor(block: () -> Unit)
}

fun Made(block: () -> String): String = "function"

// A spread array of lambdas that arrayOf's postponed T leaves to each
// candidate, and a class's constructor and a function of its name that
// both take a lambda's result, are ambiguous.
fun testTogether() {
    spread(*arrayOf({ "" })) // ERROR ambiguous call
    Made { TODO() } // ERROR overload resolution ambiguity
}

fun interface StringSam {
    fun get(): String
}

fun nest(block: () -> Unit) = 1
fun nest(block: StringSam) = "2"

// The lambda that ends run's, postponed with run's R, is checked against
// the Unit nest(() -> Unit) expects, without coercing it, as the lambda
// is checked among other candidates.
fun testNested() {
    val r: Int = nest {
        run { { 1 } } // ERROR return type mismatch
    }
}

// A lambda written suspend { } is a suspend lambda whatever its expected
// type, so of overloads that take a function type and a suspend one, it
// calls the suspend one, as in K2 (discriminateSuspendFunctionTypeBefore).

fun foo0(f: () -> Unit): String = ""
fun foo0(f: suspend () -> Unit): Int = 0
fun foo0Receiver(f: String.() -> Unit): String = ""
fun foo0Receiver(f: suspend String.() -> Unit): Int = 0
fun foo1(f: (String) -> Unit): String = ""
fun foo1(f: suspend (String) -> Unit): Int = 0
fun fooX(f: (String) -> Unit): String = ""
fun fooX(f: suspend () -> Unit): Int = 0

fun interface Plain { fun run() }
fun interface Susp { suspend fun run() }
fun sam(p: Plain): String = ""
fun sam(p: Susp): Int = 0

fun h(g: () -> Unit) {}
fun h(g: (Int) -> Unit) {}

fun test() {
    val a: Int = foo0(suspend {})
    val b: Int = foo0Receiver(suspend { length })
    val c: Int = foo1(suspend { println(it.length) })
    val d: Int = foo1(suspend { x -> println(x.length) })
    val e: Int = fooX(suspend {})
    val f: Int = sam(suspend {})
    val g: String = foo0({}) // ERROR ambiguous call
    h(suspend {}) // ERROR none of the 2 candidates
}

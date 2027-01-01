package valuelambdas

// The lambdas, local functions and object expressions of value classes'
// members, which kotlinc compiles to static methods taking the underlying
// value: they capture the value itself, as any other variable, in the
// order they first use it ($arg0 in their classes), and the methods of
// the lambdas and local functions take their names from the members' JVM
// names, with underscores for the dashes (lam_impl$lambda$0).

@JvmInline value class Name(val s: String)

@JvmInline value class Wrap(val s: String) {
    fun lam(): () -> Int = { s.length }
    fun lamThis(): () -> Wrap = { this }
    fun nested(): () -> () -> Int = { { s.length + 1 } }
    fun noThis(): () -> Int = { 42 }
    fun capBoth(k: Int): () -> Int = { k + s.length }
    fun capAfter(k: Int): () -> Int = { s.length + k }
    fun local(): Int {
        fun loc() = s.length
        return loc()
    }
    fun localCap(k: Int): () -> Int {
        fun loc() = k + s.length
        return { loc() }
    }
    fun obj(): Any = object { override fun toString() = s }
    fun susp(k: Int): suspend () -> Int = { k + s.length }
    fun suspAfter(k: Int): suspend (Int) -> Int = { it + s.length + k }
    fun withName(n: Name): () -> Int = { n.s.length + s.length }
    fun sam(): Runnable = Runnable { println(s) }
    val prop: () -> Int get() = { s.length }
    val Name.ext: () -> Int get() = { s.length + this.s.length }
}

@JvmInline value class WrapI(val i: Int) {
    fun lam(): () -> Int = { i + 1 }
    fun lamThis(): () -> WrapI = { this }
    fun capBoth(k: Long): () -> Long = { k + i }
    fun susp(): suspend () -> Int = { i }
}

class C {
    fun m(n: Name): () -> Int = { n.s.length }
    fun local(n: Name): Int {
        fun loc() = n.s.length
        return loc()
    }
}

fun top(n: Name): () -> Int = { n.s.length }
fun topNested(n: Name): () -> () -> Int = { { n.s.length } }

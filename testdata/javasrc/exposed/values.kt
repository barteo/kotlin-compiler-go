// @JvmExposeBoxed: the boxed forms that Java calls (see Callers.java),
// and Java methods that take and return value classes.
@file:OptIn(ExperimentalStdlibApi::class)

package exposed

@JvmInline
@JvmExposeBoxed
value class Code(val code: String)

@JvmInline
@JvmExposeBoxed
value class Count(val n: Int = 3) : Comparable<Count> {
    init {
        require(n >= 0) { "negative" }
    }

    constructor(s: String) : this(s.length)

    val twice: Int get() = n * 2
    fun plus(other: Count): Count = Count(n + other.n)
    override fun compareTo(other: Count): Int = n.compareTo(other.n)
}

@JvmExposeBoxed("makeCode")
fun code(): Code = Code("made")

@JvmExposeBoxed
fun length(c: Code): Int = c.code.length

@JvmExposeBoxed("wrapped")
@JvmOverloads
fun wrap(a: String = "a", b: String = "b"): Code = Code(a + b)

@JvmExposeBoxed
fun Code.repeat(n: Int): Code = Code(code.repeat(n))

@get:JvmExposeBoxed("topCode")
val top: Code get() = Code("top")

@JvmExposeBoxed
class Holder(val code: Code, var count: Count) {
    constructor(s: String) : this(Code(s), Count(1))

    fun rename(c: Code): Holder = Holder(c, count)
    override fun toString() = "Holder(${code.code}, ${count.n})"
}

class Defaults @JvmOverloads @JvmExposeBoxed constructor(val c: Code = Code("d"), val n: Int = 1) {
    override fun toString() = "Defaults(${c.code}, $n)"
}

@JvmExposeBoxed
data class Pair2(val c: Code, val n: Int)

class Statics {
    companion object {
        @JvmExposeBoxed
        @JvmStatic
        fun make(): Code = Code("companion")

        @JvmStatic
        var current: Code = Code("cur")
            @JvmExposeBoxed get
            @JvmExposeBoxed set
    }
}

object Single {
    @JvmExposeBoxed
    @JvmStatic
    fun make(): Code = Code("object")
}

fun exposedDemo() {
    println(Callers.run())
    // Java methods that take and return the boxes.
    val c = Callers.code("java")
    println(c.code)
    println(Callers.identity(Code("id")).code)
    println(Callers.count(Count(4)).n)
    println(Callers.codes().map { it.code })
}

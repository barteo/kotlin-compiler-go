// The names of what the accessors of properties, constructors and static
// initializers make: their local functions are named after the accessor
// as kotlinc's IR names it, _get_p_$f, references' classes after the
// property, K$f$1, and the classes of copies of inline functions in them
// K$special$$inlined$f$N.
package accessornames

inline fun <reified T> mkObj(): Any = object {
    override fun toString() = T::class.java.name
}

inline fun wrap(crossinline f: () -> Int): Runnable = object : Runnable {
    override fun run() {
        println(f())
    }
}

class K(val k: Int) {
    val o: Runnable get() = object : Runnable {
        override fun run() = println(k)
    }
    val f: () -> Int get() = ::k
    var q: Int = 0
        get() {
            fun h() = field + k
            return h()
        }
        set(v) {
            fun s(w: Int) = w + k
            field = s(v)
        }
    val String.ext: Int
        get() {
            fun Int.twice() = this * 2
            return length.twice()
        }

    val g: Any get() = mkObj<String>()
    var s: Any = 1
        set(v) {
            field = mkObj<Long>()
        }
    fun m(): Any = mkObj<Int>()
    val i: Any = mkObj<Char>()

    init {
        println(mkObj<Short>())
    }

    val w: Runnable get() = wrap { k }
    val wi: Runnable = wrap { k + 1 }
    val wl: () -> Runnable get() = { wrap { k + 2 } }
}

class Statics {
    companion object {
        val c: Any = mkObj<Byte>()
    }
}

val top: Any = mkObj<Double>()
val topGet: Any get() = mkObj<Float>()

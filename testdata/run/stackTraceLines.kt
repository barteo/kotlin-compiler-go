// The line and method at the top of the stack trace of each kind of
// exception the interpreter throws itself, and of exceptions from
// callees, constructors and static initializers.

class Box(@JvmField var v: Int)

class Bad {
    companion object {
        val boom: Int = 1 / zero()
    }
}

fun zero(): Int = 0

// null, typed as anything: no null checks guard what it returns.
@Suppress("UNCHECKED_CAST")
fun <T> unsafeNull(): T = null as T

fun top(e: Throwable): String {
    val t = e.getStackTrace()[0]
    return (e as java.lang.Object).getClass().getName() + " at " + t.getMethodName() + ":" + t.getLineNumber()
}

// Runs f twice: the second time, its instructions' symbols are resolved.
fun report(f: () -> Unit) {
    var i = 0
    while (i < 2) {
        try {
            f()
            println("no exception")
        } catch (e: Throwable) {
            println(top(e))
            val c = e.cause
            if (c != null) println("  cause " + top(c))
        }
        i++
    }
}

// A @JvmField property is read and written as its field.
fun readField(): Int {
    val b: Box = unsafeNull()
    val x = 1
    return b.v + x
}

fun writeField() {
    val b: Box = unsafeNull()
    val x = 2
    b.v = x
}

fun callMethod(): String {
    val b: Any = unsafeNull()
    return b.toString()
}

fun load(): Int {
    val a: IntArray = unsafeNull()
    return a[0]
}

fun storeNull() {
    val a: IntArray = unsafeNull()
    a[0] = 1
}

fun divide(a: Int, b: Int): Int {
    val q = a
    return q / b
}

fun divideLong(a: Long, b: Long): Long {
    val q = a
    return q % b
}

fun index(a: IntArray, i: Int): Int {
    val x = i
    return a[x]
}

fun store(a: Array<Any>, v: Any) {
    val x = 0
    a[x] = v
}

fun length(): Int {
    val a: IntArray = unsafeNull()
    return a.size
}

fun cast(o: Any): String {
    val x = o
    return x as String
}

fun negative(n: Int): IntArray {
    val m = n
    return IntArray(m)
}

fun level2(): Int {
    val x = 1
    throw IllegalStateException("deep " + x)
}

fun level1(): Int {
    val y = level2()
    return y
}

fun initFails(): Int {
    val x = 1
    return Bad.boom + x
}

fun main() {
    report { readField() }
    report { writeField() }
    report { callMethod() }
    report { load() }
    report { storeNull() }
    report { divide(1, 0) }
    report { divideLong(1L, 0L) }
    report { index(IntArray(2), 5) }
    report { index(IntArray(2), -1) }
    @Suppress("UNCHECKED_CAST")
    val strings: Array<Any> = arrayOf<String>("a") as Array<Any>
    report { store(strings, 1) }
    report { length() }
    report { cast(1) }
    report { negative(-3) }
    report { level1() }
    report { initFails() }
}

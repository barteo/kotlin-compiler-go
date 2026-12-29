// The types a lambda declares for its parameters constrain a generic
// candidate's variables during resolution, as in K2: one whose bounds they
// contradict gives way to the next level of scope, a top-level function or
// an extension.

fun <T> foo(f: (T) -> Unit) = "top"
fun <T> bar(f: (T) -> Unit) = "top"
fun <T> baz(f: (T, Int) -> Unit) = "top"
fun <T> R.ext(f: (T) -> Unit) = "ext"

class R {
    fun <T : Number> foo(f: (T) -> Unit) = "recv"
    fun <T : Number> ext(f: (T) -> Unit) = "member"
}

class K {
    fun <T : Number> foo(f: (T) -> Unit) = "member"
    fun <T : CharSequence> bar(f: (T) -> Unit) = "member"
    fun <T : Number> baz(f: (T, Int) -> Unit) = "member"
    fun t1() = foo { x: String -> }
    fun t2() = foo { x: Int -> }
    fun t3() = bar(fun(x: Int) {})
    fun t4() = bar { x: String -> }
    fun t5() = baz { x: String, y -> }
}

fun local(): String {
    fun <T : Number> foo(f: (T) -> Unit) = "local"
    return foo { x: String -> } + " " + foo { x: Long -> }
}

fun recv() = with(R()) { foo { x: String -> } + " " + foo { x: Int -> } }

fun ext() = R().ext { x: String -> } + " " + R().ext { x: Int -> }

fun main() {
    val k = K()
    println(listOf(k.t1(), k.t2(), k.t3(), k.t4(), k.t5()))
    println(local())
    println(recv())
    println(ext())
}

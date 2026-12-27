// A generic call whose bound several candidates' parameters meet leaves
// its type parameter uninferred, as in K2: StringBuilder's append takes a
// String, a CharSequence and an Any? alike. Nor is an extension called
// instead, for a Kotlin class's members as for a Java class's.
@Suppress("UNCHECKED_CAST")
fun <T : CharSequence> text(): T = "text" as T

class B {
    fun ap(x: Any?) = 1
    fun ap(x: String) = 2
    fun ap(x: StringBuffer) = 3
    fun ap(x: Int) = 4
}

fun B.ap(vararg x: String) = 5

fun main() {
    val sb = StringBuilder()
    sb.append(text()) // ERROR cannot infer type for type parameter 'T'
    println(sb)
    println(B().ap(text())) // ERROR cannot infer type for type parameter 'T'
}

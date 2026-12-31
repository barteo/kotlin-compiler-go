@file:Suppress("INVISIBLE_MEMBER", "INVISIBLE_REFERENCE")
// The standard library's forEach and addSuppressed, annotated
// @HidesMembers, are called before a class's members of the name that
// take the arguments too, as in K2, but not where they can't take them;
// the annotation on a function of another name hides nothing.
class C : Iterable<Int> {
    override fun iterator() = listOf(1, 2).iterator()
    fun forEach(a: (Int) -> Unit) = println("member")
}
class MC : AbstractMap<String, Int>() {
    override val entries = mapOf("k" to 1).entries
    fun forEach(a: (Map.Entry<String, Int>) -> Unit) = println("member")
}
class Ex : Exception() { fun addSuppressed(e: Throwable, x: Int = 0) = println("member") }
class A { fun foo() = "member" }
@kotlin.internal.HidesMembers fun A.foo() = "ext"
fun main() {
    C().forEach { println(it) }
    with(C()) { forEach { println(it) } }
    MC().forEach { println(it.key) }
    MC().forEach { k, v -> println(k + v) }
    java.util.ArrayList(listOf(3)).forEach { println(it) }
    val l: List<Int> = listOf(4)
    l.forEach { println(it) }
    l.forEach(::println)
    Ex().addSuppressed(RuntimeException())
    val e = Ex(); e.addSuppressed(e, 1)
    listOf(5).forEach(java.util.function.Consumer { println(it) })
    println(A().foo())
}

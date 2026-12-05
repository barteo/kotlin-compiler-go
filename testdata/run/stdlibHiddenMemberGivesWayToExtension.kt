abstract class Scope {
    @Deprecated("Use the extension", level = DeprecationLevel.HIDDEN)
    fun menu(open: Boolean, content: () -> String): String = "member " + content()

    @Deprecated("Use the extension", level = DeprecationLevel.HIDDEN)
    fun item(label: String): String = "member $label"

    fun item(n: Int): String = "member $n"
}

class Box : Scope()

fun Scope.menu(open: Boolean, content: () -> String): String = "ext $open " + content()

fun Scope.item(label: String): String = "ext $label"

fun <S : Scope> S.item(label: String, suffix: () -> String): String = "generic ext $label" + suffix()

fun main() {
    val s = Box()
    println(s.menu(true) { "a" })
    println(s.menu(open = false, content = { "b" }))
    println(s.item("c"))
    println(s.item(1))
    println(s.item("d") { "!" })
    with(s) {
        println(menu(open = true) { "e" })
        println(item("f"))
        println(item(2))
    }
}

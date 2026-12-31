// What a String is added to is an Any?, also to a call whose lambda says its type.
class Rule {
    fun <T> run(action: () -> T): T = action()
}

fun <T> free(action: () -> T): T = action()
val xs = listOf(1, 2)

fun fails(r: Rule): Nothing = error("d: " + r.run { xs.let { i -> i.map { "$it@" } } })

fun main() {
    println("a: " + Rule().run { xs.map { "$it" } })
    println("b: " + free { xs.let { i -> i.map { "$it@" } } })
    println("c: " + free { null })
    println("d: " + xs.let { i -> i.map { "$it@" } })
    try {
        fails(Rule())
    } catch (e: IllegalStateException) {
        println(e.message)
    }
}

import plan.*

fun main() {
    val items = listOf(Item("ax"), Item("b"))
    println(Plan.matches(items, "x"))
    println(Plan.matches(items.map { Entry(it) }, "x"))
}

// Hello world through the Kotlin standard library: collections,
// lambdas and string building load and run stdlib classes.
fun main() {
    val words = listOf("Hello", "world")
    val counts = words.associateWith { it.length }
    println(words.joinToString(", ", postfix = "!") + " " + counts)
}

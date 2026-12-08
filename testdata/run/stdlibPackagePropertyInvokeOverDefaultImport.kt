// A property of the file's package whose value is a function with a
// receiver, x.f(), is invoked before a function of the default imports
// with the name: as in kotlinc, each level of scope is tried in turn,
// and the package's level comes before the default imports' kotlin.text.
// JDK methods that Kotlin's String doesn't have, as String.repeat(int),
// aren't members that come first. A member of the receiver still is, and
// a function of the package's level comes before its property. With an
// implicit receiver, f() rather than this.f(), kotlinc calls kotlin.text's.

val repeat: String.(Int) -> String = { n -> if (n <= 0) "end" else "p$n," + this.repeat(n - 1) }

val uppercase: String.() -> String = { "property uppercase of $this" }

val isBlank: String.() -> String = { "property isBlank of $this" }

val compareTo: String.(String) -> Int = { 42 }

val get: String.(Int) -> Char = { 'x' }

val trimAll: String.() -> String = { "property trimAll" }

fun String.trimAll(): String = "function trimAll of $this"

fun main() {
    println("ab".repeat(3))
    println("ab".uppercase())
    println(" ".isBlank())
    println("a".compareTo("b"))
    println("ab".get(0))
    println("ab".trimAll())
    val s = "cd"
    println(s.repeat(1))
    println(with("q") { repeat(2) + isBlank() + uppercase() + trimAll() })
    println(with("q") { this.repeat(2) + this.isBlank() + this.uppercase() + this.trimAll() })
}

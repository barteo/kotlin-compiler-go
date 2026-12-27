// A lambda that ends a branch of an if or a when after other statements,
// passed to a generic call, takes its parameters' types from the call, as
// the branches of K2's synthetic call: the statements run first, and the
// lambda sees their locals and the smart casts of the branch's condition.
fun describe(flag: Boolean, x: Any): List<String> {
    val words = listOf("a", "bb", "ccc")
    return words.map(
        if (flag) {
            val suffix = "!"
            println("flag");
            { it + it.length + suffix }
        } else if (x is String) {
            println("string");
            { it + x.length }
        } else {
            { it }
        }
    )
}

fun pick(n: Int): List<Int> = listOf(1, 2, 3).filter(
    when (n) {
        0 -> {
            println("none");
            { false }
        }
        1 -> {
            val limit = 2
            { it < limit }
        }
        else -> { { true } }
    }
)

fun main() {
    println(describe(true, 1))
    println(describe(false, "xyz"))
    println(describe(false, 1))
    println(pick(0))
    println(pick(1))
    println(pick(2))
    var count = 0
    val sums = listOf(1, 2).map(if (count == 0) { count++; { it * 10 + count } } else { { it } })
    println("$sums $count")
}

// ::id is the member function, not the local variable of its name, where a function is expected.
class Read {
    private fun id(s: String): Int? = s.toIntOrNull()

    fun all(xs: List<String>): List<Int> {
        val id = 3
        return xs.mapNotNull(::id).map { it + id }
    }
}

object Reads {
    private fun id(s: String): Int? = s.toIntOrNull()

    fun all(xs: List<String>): List<Int> {
        val id = 4
        return xs.mapNotNull(::id).map { it + id }
    }
}

fun main() {
    println(Read().all(listOf("1", "x", "2")))
    println(Reads.all(listOf("1", "x")))
}

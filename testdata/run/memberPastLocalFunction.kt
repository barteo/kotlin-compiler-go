// A local function that can't take the arguments gives way to a member of its name.
class Lines {
    private fun added(kind: Int, text: String?, id: String, line: Int): Long = kind.toLong() + line + id.length + (text?.length ?: 0)

    fun one(): Long {
        fun added(line: Int): Long = added(1, null, "ab", line)
        return added(5)
    }

    private fun off(a: String, b: String): String = a + b

    fun two(): String {
        fun off(a: String): String = off(a, "z")
        return off("q")
    }
}

object Offsets {
    private fun at(a: Int, b: Int): Int = a * b

    fun three(): Int {
        fun at(a: Int): Int = at(a, 3)
        return at(4)
    }
}

fun main() {
    println(Lines().one())
    println(Lines().two())
    println(Offsets.three())
}

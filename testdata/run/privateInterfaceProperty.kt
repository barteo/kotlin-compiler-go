// An interface's private property isn't inherited: a subclass may have its own of the name, of any type.
sealed interface Change {
    val target: String

    data class Rename(val name: String) : Change {
        override val target get() = name
        val op: Int get() = 3
    }

    class Move(override val target: String) : Change {
        fun op() = "move"
    }

    private val op: String get() = "of " + target

    fun text() = op
}

fun main() {
    val r = Change.Rename("a")
    println("${r.op} ${r.text()}")
    val m = Change.Move("b")
    println("${m.op()} ${m.text()}")
}

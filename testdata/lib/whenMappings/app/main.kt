import modes.*

fun main() {
    for (m in Mode.entries) {
        println("$m ${describe(m)} ${pick(m, { "read" }, { "other" })} ${Opener(m).open("f")} ${Opener(m).flags()}")
        val local = when (m) {
            Mode.NONE -> "none"
            Mode.READ -> "read"
            else -> "write"
        }
        println(local)
    }
    println(describe(null))
}

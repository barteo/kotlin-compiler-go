package fixture

// A file without errors next to one with them: its findings are those of
// a module without errors.

fun clean(s: String?, t: String): String {
    val u = t?.length
    return s.toString() + u
}

private fun helper(): Int = 1

fun callsHelper(): Int {
    var n = helper()
    return n
}

package fixture

// The errors here: a type mismatch, unresolved calls and names, and a
// variable of an unresolved type. The rules that need types still see
// what resolved around them, as under FIR: nothing here that is used
// may be reported as unused.

internal val brokenOnPurpose: Int = "not an int"

class Holder(private val names: List<String>) {
    private val count = names.size
    private val unused = 1

    fun total(): Int {
        var sum = 0
        for (n in names) sum += n.length
        val label = describe(sum)
        println(label)
        return sum + count + nope()
    }

    private fun describe(n: Int) = "n=$n"
}

fun usesBroken(): Int {
    val x = brokenOnPurpose + 1
    return x
}

fun unresolvedName(s: String?): String {
    val r = missing.value
    val t: Missing = r
    return s.toString() + t
}

fun spread(vararg xs: Int): Int = xs.sum() + nope(*xs)

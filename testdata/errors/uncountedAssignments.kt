// Assignments kotlinc reports without counting them: a captured val's
// initialization in a lambda leaves the val unassigned, and ++ or -- on a
// nullable number reports UNSAFE_CALL but narrows the variable to non-null.
fun exec(f: () -> Unit) = f()

class Member {
    val a: String

    init {
        exec {
            a = "12" // ERROR initialization of captured member values
        }
        a = "34"
    }
}

fun local() {
    val b: String
    exec {
        b = "12" // ERROR captured values cannot be initialized
    }
    b = "34"
    println(b)
}

fun inc(n: Int?) {
    var x = n
    x++ // ERROR cannot be applied to Int?
    val y: Int = x
    var c: Char? = null
    c-- // ERROR cannot be applied to Char?
}

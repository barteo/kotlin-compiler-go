package av

// Declarations a later API version than the program's makes available:
// with -api-version 2.3, those of @SinceKotlin("2.4") are hidden from
// calls, and the types, as kotlinc's API_NOT_AVAILABLE.

@SinceKotlin("2.4")
fun newFun(): Int = 1

fun newFun(x: Int = 0): Int = 2

@SinceKotlin("2.3")
fun oldFun(): Int = 3

@SinceKotlin("2.4")
class NewClass {
    fun m(): Int = 4
}

@SinceKotlin("2.4")
typealias NewAlias = String

class Holder @SinceKotlin("2.4") constructor(val x: Int) {
    constructor() : this(0)

    @SinceKotlin("2.4")
    fun newMember(): Int = x

    @SinceKotlin("2.4")
    val newProp: Int get() = x
}

@SinceKotlin("2.4")
val newTop: Int get() = 5

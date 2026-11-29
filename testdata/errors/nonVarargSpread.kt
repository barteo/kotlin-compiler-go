// A spread into a parameter that isn't a vararg, of a function that has
// one: as kotlinc, NON_VARARG_SPREAD at the *, and the call resolved as
// if the argument weren't spread.
fun join(x: Int, vararg a: String): Int = x + a.size

fun test(a: Array<String>) {
    join(*1, "2") // ERROR the spread operator (*foo) can only be applied in a vararg position
    join(x = *1, a = a) // ERROR the spread operator (*foo) can only be applied in a vararg position
    join(1, *a)
}

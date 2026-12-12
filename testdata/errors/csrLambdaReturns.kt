// kotlinc: -Xcontext-sensitive-resolution
// A simple name a lambda ends with, whose result is a type variable,
// resolves by the classes of the values it returns before it, as K2's
// lower bounds of the variable: Y of myRun { if (b) return@myRun E.X; Y }.
// Without those, it is unresolved.

enum class E { X, Y }

sealed class S {
    data object A : S()
    data object B : S()
}

fun <T> myRun(b: () -> T): T = b()

fun test(b: Boolean) {
    val e: E = myRun {
        if (b) return@myRun E.X
        Y
    }
    val s = myRun {
        if (b) return@myRun S.A
        B
    }
    myRun {
        if (b) return@myRun 1
        Y // ERROR unresolved reference: Y
    }
}

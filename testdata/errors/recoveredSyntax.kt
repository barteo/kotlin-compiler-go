// Syntax errors that FIR keeps the code around, which kc's checker then
// checks, as kotlinc's: the file is recovered from psi's tree.

annotation class A

fun whenEntries(x: Int, y: Int) {
    when {
        is Missing, is String // ERROR unresolved or unsupported type: Missing
    }
    when {
        x > 0, y > 0,, x < 0 -> 1 // ERROR use '||' instead of commas
    }
}

annotation class Untyped(vararg val value = [1, 2]) // ERROR invalid type of annotation member

fun fileTarget(@file A x: Int) {} // ERROR '@file:' annotations could be applied only to the file

class Get {
    operator fun get(a: Int, b: Int, c: Int) = 0
}

fun indices(getter: Get, a: Int, c: Int) {
    getter[a, , c] // ERROR no function 'get' takes 2 arguments
    getter[a, ,] // ERROR Expecting an index element
}

fun emptyArguments() {
    two(, i = 1) // ERROR an argument is already passed for this parameter: i
}

fun two(i: Int, s: String) {}

class NoPlus

fun plusOnTheRight(arg: NoPlus) {
    arg+ // ERROR unresolved reference: plus
}

fun missingLeft(a: Int) {
    a in ) // ERROR unresolved reference: in
    13+~/12 // ERROR unresolved reference: /
}

fun resolvedOnTheLeft(a: Int) {
    a + // ERROR Expecting an element
}

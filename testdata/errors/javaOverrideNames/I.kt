// Java methods that override functions of Kotlin take their parameter
// names, as with K2: calls can name them, and a name of the Java source
// isn't one.

interface I {
    fun foo(a: Int, b: Int): Int
}

interface I2 {
    fun foo(aa: Int, bb: Int): Int
}

fun test() {
    J2().foo(1, b = 2)
    J2().foo(1, bx = 2) // ERROR cannot find a parameter with this name: bx
    J4().foo(1, b = 2)
    J4().foo(a = 1, b = 2)
    J4().foo(1, bxx = 2) // ERROR cannot find a parameter with this name: bxx
    J3().foo(1, b = 2) // ERROR named argument is prohibited for parameter with an ambiguous name
    J3().foo(1, bb = 2) // ERROR named argument is prohibited for parameter with an ambiguous name
    J3().foo(1, 2)
}

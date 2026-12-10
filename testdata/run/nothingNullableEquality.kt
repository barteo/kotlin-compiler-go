// A call whose result is Nothing? runs when it is compared, on either
// side, with null or with another value: foo(null) == bar() runs foo.
var entered = 0

fun <T> foo(t: T): T {
    entered++
    return t
}

fun bar(): Any? {
    entered++
    return null
}

fun main() {
    if (foo(null) == null) println("a $entered")
    if (null == foo(null)) println("b $entered")
    if (foo(null) == foo(null)) println("c $entered")
    if (foo(null) == bar()) println("d $entered")
    if (foo(null) != bar()) println("unreachable") else println("e $entered")
    val a: Any? = "x"
    println(a == foo(null))
    println(entered)
}

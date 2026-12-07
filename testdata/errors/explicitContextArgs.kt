// kotlinc: -Xexplicit-context-arguments
// Context arguments passed by name, as ExplicitContextArguments allows.
class A
class B

context(a: A) fun needsA() {}
context(a: A, b: B) fun needsBoth() {}
context(a: Int) fun foo2(b: String) {}
context(_: String) fun unnamed() {}
context(c: String) fun mixed(s: String, s2: String) {}
context(t: T) fun <T> generic(): T = t

fun explicit() {
    needsA(a = A())
    needsBoth(b = B(), a = A())
    foo2("", a = 1)
    mixed(s = "", "", c = "")
    val s: String = generic(t = "")
}

fun problems() {
    needsA() // ERROR no context argument for 'a: A' found
    needsA(a = B()) // ERROR B but A was expected
    needsA(b = B()) // ERROR cannot find a parameter with this name: b
    needsBoth(a = A()) // ERROR no context argument for 'b: B' found
    needsA(A()) // ERROR no context argument for 'a: A' found
    needsBoth(a = A(), B()) // ERROR mixing named and positioned arguments
    foo2(a = 42, b = "42", a = 42) // ERROR already passed for this parameter: a
    unnamed(_ = "") // ERROR no context argument for '_: String' found
    val i: Int = generic(t = "") // ERROR String but Int was expected
}

context(a: A)
fun fromContext() {
    needsA()
    needsBoth(b = B())
}

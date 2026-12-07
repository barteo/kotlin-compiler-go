// kotlinc: -Xexplicit-context-arguments
// Java methods that override Kotlin functions with context parameters,
// which they take first: K2 sees the calls as the Java method's, whose
// names aren't stable, so a name that any of the functions it overrides,
// directly or not, gives the parameter otherwise is ambiguous. An
// anonymous context parameter names none.

interface I { context(s: String) fun foo() }
interface I2 { context(s2: String) fun foo() }
interface I3 { context(_: String) fun foo() }
interface I4 : I2 { context(s: String) override fun foo() }

fun test(j: J, j2: J2, j3: J3, j4: J4, j5: J5) {
    j.foo(s = "")
    j2.foo(s = "") // ERROR named argument is prohibited for parameter with an ambiguous name
    j2.foo(s2 = "") // ERROR named argument is prohibited for parameter with an ambiguous name
    j3.foo(s = "")
    j4.foo(s = "") // ERROR named argument is prohibited for parameter with an ambiguous name
    j4.foo(s2 = "") // ERROR named argument is prohibited for parameter with an ambiguous name
    j5.foo(s = "") // ERROR named argument is prohibited for parameter with an ambiguous name
    j5.foo(s2 = "") // ERROR named argument is prohibited for parameter with an ambiguous name
    j.foo(t = "") // ERROR cannot find a parameter with this name: t
}

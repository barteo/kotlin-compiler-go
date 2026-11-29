// What K2 reports for names that resolve to something else than a value.

open class A {
    private val secret = 1
}

class B : A()

class Outer {
    class Nested
}

class Foo {
    fun prop(): Int = 1
}

fun test(b: B, f: Foo) {
    b.secret // ERROR cannot access 'secret': it is private
    f.prop // ERROR function invocation 'prop()' expected
    val n = Outer.Nested // ERROR class 'Outer.Nested' cannot be used as a value
    f.missing // ERROR unresolved reference: missing
}

// JAVA_CLASS_INHERITS_KT_PRIVATE_CLASS: the members of a Java class
// that extends a private Kotlin class, a class nested in one, or
// implements a private interface through a public class.

private class Outer {
    open class Base1 {
        fun foo() {}
    }
}

private open class Base2 {
    fun foo() {}
}

private interface BaseInterface {
    fun foo() = 0
}

public open class Base3 : BaseInterface

fun test1() {
    J1().foo() // ERROR Java class '/Outer.Base1' declaring this member directly or indirectly extends the private Kotlin class 'Outer.Base1'.
}

fun test2(a: J1) {
    a.foo() // ERROR Java class '/Outer.Base1' declaring this member
    J2().foo() // ERROR extends the private Kotlin class 'Base2'.
}

fun test3() {
    J3().foo() // ERROR Java class '/BaseInterface' declaring this member directly or indirectly extends the private Kotlin class 'BaseInterface'.
}

fun test4() {
    Base3().foo()
}

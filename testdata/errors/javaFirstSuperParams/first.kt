// A member a class inherits from several supertypes has the parameter
// types of the first supertype's, as K2's intersection override
// (KT-50850): a Java method's String! takes a String?, a Kotlin
// function's String doesn't.

abstract class Derived : Base {
    override fun delete(s: String) {}
}

abstract class KotlinBase {
    open fun remove(s: String) {}
}

class InterfaceThenClass : Base, Derived()
class ClassThenInterface : Derived(), Base

class JavaThenKotlin : JavaBase, KotlinBase()
class KotlinThenJava : KotlinBase(), JavaBase

fun test(a: InterfaceThenClass, b: ClassThenInterface, c: JavaThenKotlin, d: KotlinThenJava, s: String?) {
    a.delete(s)
    b.delete(s) // ERROR type mismatch
    c.remove(s)
    d.remove(s) // ERROR type mismatch
}

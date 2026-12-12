// A Java source's simple name of an inner class that it inherits from a
// Kotlin class whose supertype gives the outer class type arguments has
// them, as javac's signature: NestedInSuperClass in J1, which extends
// KFirst : SuperClass<String>(), is SuperClass<String>.NestedInSuperClass,
// and in J2 extends KMid<Long>, where KMid<X> : SuperClass<X>(),
// SuperClass<Long>.NestedInSuperClass. A static nested interface
// inherited through SuperI<Int> resolves too.

class KSub : J1()

open class KFirst : SuperClass<String>(), SuperI<Int>

open class KMid<X> : SuperClass<X>()

abstract class SuperClass<T> {
    inner open class NestedInSuperClass {
        fun nested(x: T) {}
    }
}

interface SuperI<E> {
    interface NestedInI<F> {
        fun nestedI(f: F) {}
    }
}

fun main(k: KSub, j: J2, vString: SuperClass<String>.NestedInSuperClass, vInt: SuperClass<Int>.NestedInSuperClass) {
    k.getImpl().nestedI(vString)
    k.getImpl().nestedI(vInt) // ERROR type mismatch
    k.getNestedSubClass().nested("")
    k.getNestedSubClass().nested(1) // ERROR type mismatch
    j.get().nested(1L)
    j.get().nested("") // ERROR type mismatch
}

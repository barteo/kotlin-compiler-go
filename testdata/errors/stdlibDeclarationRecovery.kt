// kotlinc: -Xcompanion-blocks
// Declarations psi recovers from are kept, as FIR keeps them: a
// companion block's annotations without a declaration, a nameless
// function of modifiers and a block, nameless primary constructor
// parameters, and an initializer or a body missing after =. A package
// name with type arguments resolves to nothing.
class C {
    companion {
        fun t() {}
        @Anno // ERROR unresolved reference: Anno
    }
    @Anno2 // ERROR function declaration must have a name
    companion { // ERROR modifier 'companion' is not applicable to 'member function'
        fun t3() {}
    }
}

data class A(val x: Int, val : Int, val : Int) // ERROR conflicting declarations

abstract class B {
    abstract var x: Int
    abstract fun foo(): Int
}

abstract class D : B() {
    override abstract var x: String = ? // ERROR type of 'x' doesn't match
    override abstract fun foo(): String = // ERROR return type of 'foo' is not a subtype
}

fun noBody(): Int = // ERROR function 'noBody' must have a body

val p = kotlin<Int>.annotation.AnnotationTarget.FIELD // ERROR unresolved reference: kotlin
val q = kotlin.annotation<Int>.AnnotationTarget.FIELD // ERROR unresolved reference: annotation

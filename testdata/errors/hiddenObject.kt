// Since Kotlin 2.4 (SkipHiddenObjectsInResolution, KT-82555) an object
// or companion deprecated with level HIDDEN gives way to a value further
// out, and is used, as an error, only if there is none.

class C {
    @Deprecated("", level = DeprecationLevel.HIDDEN)
    companion object
}

fun f() = C // ERROR 'C.Companion' is deprecated with level HIDDEN

class Outer {
    class D {
        @Deprecated("", level = DeprecationLevel.HIDDEN)
        companion object

        fun foo() = D // the top-level D
    }
}

object D

// A hidden object still conflicts with a property of its name.
object Obj {
    @Deprecated("", level = DeprecationLevel.HIDDEN)
    object Nested // ERROR redeclaration: Nested

    val Nested get() = 42 // ERROR redeclaration: Nested
}

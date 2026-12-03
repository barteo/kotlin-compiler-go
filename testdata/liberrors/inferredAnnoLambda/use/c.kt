// deps: lib2
// A lambda that isn't inlined has the types of its implicit parameters
// written out, with their type annotations: one of a class the class
// path doesn't have is an error, as the type of a declaration is.

fun <T> T.accept(arg: (T) -> Unit) {}

inline fun <reified T> T.acceptNoInline(noinline arg: (T) -> Unit) {}

inline fun <reified T> T.acceptCrossInline(crossinline arg: (T) -> Unit) {}

fun <T> take(t: T, arg: (T) -> Unit) {}

fun local() {
    val x = f()
    val nullableX = nullableF()
    val typed: String = f()
    x.let {}
    x.accept {} // ERROR type annotation class 'Anno' of the inferred type is inaccessible
    nullableX?.accept {} // ERROR type annotation class 'Anno' of the inferred type is inaccessible
    x.acceptNoInline {} // ERROR type annotation class 'Anno' of the inferred type is inaccessible
    x.acceptCrossInline {}
    take(x) { y -> } // ERROR type annotation class 'Anno' of the inferred type is inaccessible
    take(x) { y: String -> }
    typed.accept {}
}

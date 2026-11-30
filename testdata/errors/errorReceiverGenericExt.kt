// A call with a lambda on a receiver of the error type, of the one
// generic extension of its name: as in K2, neither its type parameters
// nor the lambda's parameters of their types are inferred.

interface MyFlow<out R>
fun <X, Y> MyFlow<X>.flatMapIt(transform: (value: X) -> MyFlow<Y>): MyFlow<Y> = TODO()
fun <E> MyFlow<E>.each(action: (E) -> Unit) {}

val x = nonExistingFunction() // ERROR unresolved reference: nonExistingFunction

fun main() {
    x.flatMapIt { y -> // ERROR cannot infer type for type parameter 'X'
        TODO()
    }
    x.each { } // ERROR cannot infer type for type parameter 'E'
    x.each { e: String -> }
}

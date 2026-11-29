// A type argument inferred out of a bound over its type parameter, as
// K2 judges it: a bound over the parameter alone, B<X> or Enum<E>, is
// an error, and one over it and the call's other type parameters,
// C<X, S>, only a warning (UPPER_BOUND_VIOLATED_DEPRECATION_WARNING),
// as in KT-85405. A written _ is an explicit type argument to K2.
// Without another constraint, a bound over the parameter and the call's
// other type parameters is no self type K2 approximates with a star, as
// it does B<X> or C<X, String>: X of makeC("") can't be inferred.
interface Sh<T>
interface B<X : B<X>>
interface C<X : C<X, S>, S>
class L<out E>

fun <X : B<X>> make(): X = TODO()
fun <E : Enum<E>> enumFun(): L<E> = TODO()
fun <E> en(): E where E : Enum<E>, E : Sh<String> = TODO()
fun <X : C<X, S>, S> makeC(s: S): X = TODO()
fun <T, Q> T.rt(): T where Q : C<Q, T>, Q : Sh<T> = this
fun <X : C<X, String>> makeOwn(): X = TODO()
fun <X : C<X, S>, S> takeS(s: S): S = s

fun selfOnly() {
    val b: B<*> = make() // ERROR inferred type B<*> of type parameter 'X' is not a subtype of B<B<*>>
    val l: L<Any> = enumFun() // ERROR inferred type Any of type parameter 'E' is not a subtype of Enum<Any>
    en() // ERROR is not a subtype of Enum<Sh<String>>
}

fun dependent(x: String) {
    val c: C<*, *> = makeC("")
    val a: Any = makeC("")
    x.rt()
}

fun underscores() {
    val c: C<*, *> = makeC<_, _>("") // ERROR type parameter 'X' must be subtype of 'C<C<*, *>, String>'
}

fun uninferred() {
    makeC("") // ERROR cannot infer type for type parameter 'X'
    val x = makeC("") // ERROR cannot infer type for type parameter 'X'
    takeS("") // ERROR cannot infer type for type parameter 'X'
    makeOwn()
    make()
}

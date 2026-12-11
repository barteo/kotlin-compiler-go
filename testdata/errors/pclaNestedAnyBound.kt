// An extension on Controller<out Any?> called in a builder's lambda
// gives the builder's variable the bound Any?, which infers it, as in
// K2.

interface Base
interface Controller<T> : Base {
    fun yield(t: T) {}
}

fun <S> generate(g: Controller<S>.() -> Unit): S = null!!

fun Base.baseExtension() {}
fun Controller<out Any?>.outNullableAnyExtension() {}

val inferred = generate {
    outNullableAnyExtension()
}

val check: Any? = inferred

val base = generate { // ERROR cannot infer type for type parameter 'S'
    baseExtension()
}


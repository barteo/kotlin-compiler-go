// A reference to a generic function without an expected type, in a
// builder's lambda: its type parameters are inferred with the builder's
// variables, from the calls of the reference after it, as in K2.

class ScopeOwner<S>(val s: S) {
    fun <A> memberFunction(arg: A): String = "m:$s:$arg"
    inner class InnerKlass<C>(val arg: C)
}

fun <S, B> ScopeOwner<S>.ext(arg: B): String = "e:$s:$arg"

fun <T> pcla(lambda: (MutableList<T>) -> Unit): MutableList<T> = mutableListOf<T>().also(lambda)

fun inferred() = pcla { l ->
    l.add(ScopeOwner(7))
    val member = l.get(0)::memberFunction
    member("a")
    val extension = l[0]::ext
    extension(42)
    val inner = l[0]::InnerKlass
    inner("x")
}

fun uninferred() = pcla { l ->
    l.add(ScopeOwner(7))
    val member = l.get(0)::memberFunction // ERROR cannot infer type for type parameter 'A'
}

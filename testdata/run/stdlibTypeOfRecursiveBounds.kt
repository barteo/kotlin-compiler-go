import kotlin.reflect.KType
import kotlin.reflect.KTypeParameter
import kotlin.reflect.typeOf

// typeOf of non-reified type parameters with recursive bounds, which
// Kotlin 2.5 builds (JvmSupportRecursiveTypeOf): the type parameters met
// more than once are built first, into locals, then given their bounds.
// Through reified type parameters of inline functions too, where kc
// recursed without end before.

fun <T : Comparable<T>> recursive() = typeOf<List<T>>()
fun <T : Comparable<T>> twice() = typeOf<Map<T, T?>>()
fun <T : Comparable<U>, U : Comparable<T>> mutual() = typeOf<Pair<T, U>>()
fun <T : Number> repeated() = typeOf<Map<T, T>>()
fun <T, U : List<T>> chain() = typeOf<List<U>>()
fun <A, B : List<A>> chained() where A : Comparable<B> = typeOf<List<B>>()
fun <T> both() where T : Comparable<T>, T : CharSequence = typeOf<List<T>>()

class C<T : Comparable<T>> {
    fun f() = typeOf<List<T>>()
}

inline fun <reified T> setOf() = typeOf<Set<T>>()
inline fun <reified T> viaInline() = setOf<T>()

fun <T : Comparable<T>> inlined(): KType {
    viaInline<List<T>>()
    return setOf<List<T>>()
}

fun param(t: KType): KTypeParameter = t.classifier as KTypeParameter

fun bounds(t: KType): String {
    val p = param(t)
    return "${p.name} : ${p.upperBounds}"
}

fun main() {
    val r = recursive<Int>()
    println(r)
    println(bounds(r.arguments[0].type!!))
    val tw = twice<String>()
    println(tw)
    println(tw.arguments[0].type == tw.arguments[1].type)
    println(param(tw.arguments[0].type!!) == param(tw.arguments[1].type!!))
    val m = mutual<Nothing, Nothing>()
    println(m)
    println(bounds(m.arguments[0].type!!))
    println(bounds(m.arguments[1].type!!))
    val u = param(m.arguments[0].type!!).upperBounds[0].arguments[0].type!!
    println(bounds(u))
    println(repeated<Int>())
    println(bounds(repeated<Int>().arguments[1].type!!))
    val ch = chain<Int, List<Int>>()
    println(ch)
    println(bounds(ch.arguments[0].type!!))
    println(bounds(param(ch.arguments[0].type!!).upperBounds[0].arguments[0].type!!))
    val cd = chained<Nothing, List<Nothing>>()
    println(cd)
    println(bounds(cd.arguments[0].type!!))
    println(bounds(param(cd.arguments[0].type!!).upperBounds[0].arguments[0].type!!))
    println(both<String>())
    println(bounds(both<String>().arguments[0].type!!))
    println(C<Int>().f())
    println(bounds(C<Int>().f().arguments[0].type!!))
    val i = inlined<Int>()
    println(i)
    println(bounds(i.arguments[0].type!!.arguments[0].type!!))
}

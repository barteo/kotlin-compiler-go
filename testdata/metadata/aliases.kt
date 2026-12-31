// Types written with typealiases, whose abbreviations kotlinc keeps in
// metadata at every level of the type, and annotations written on types
// and type parameters: see TestMetadataDump.
package aliases

@Target(AnnotationTarget.TYPE) annotation class TA(val v: String = "")
@Target(AnnotationTarget.TYPE_PARAMETER) annotation class TP
@Target(AnnotationTarget.TYPE_PARAMETER) @Retention(AnnotationRetention.SOURCE) annotation class SourceTP

typealias Id = String
typealias IdAlias = Id
typealias Ids = List<Id>
typealias P2<T> = Pair<T, T>
typealias LP<T> = List<P2<T>>
typealias Fn = (Int) -> Id
typealias Handler<E> = suspend (E, Id) -> Unit
typealias MapOf<K, V> = Map<K, List<V>>
typealias Annotated = @TA("rhs") Id
typealias NId = Id?
typealias Star = List<*>
typealias Out<T> = List<out T>
typealias Nested<T> = Map<Id, LP<T>>
typealias Ctx = context(Id) Id.(Int) -> Id

class Holder {
    typealias Inner = Map<Id, Id>
    fun inner(): Inner = emptyMap()
}

interface I<T>
abstract class Base<T>(t: T)
class Impl(x: Id) : Base<P2<Id>>(x to x), I<LP<Int>>

class C<@TP Q : Id>(val n: Id, val l: List<Id?>) : I<Ids> {
    fun f(x: P2<Int>, y: Fn?): IdAlias = ""
    fun e(): Exception = Exception()
    fun a(): ArrayList<Id> = ArrayList()
    val p: @TA List<@TA String> = emptyList()
    fun Id.ext() {}
}

fun top(n: Ids?): Id? = null
val tp: Map<Id, Fn> = emptyMap()
fun lp(a: LP<Id>, b: Nested<Long>?, vararg c: Id, d: Handler<Id>, e: MapOf<Id, P2<Int>>): Annotated = ""
fun nid(): NId = null
fun star(s: Star, o: Out<Id>): List<@TA Id> = emptyList()
fun <@SourceTP T : Id, R> T.gen(r: R) where R : Comparable<Id> = Unit
val Id.ext: P2<Id> get() = this to this
fun ctx(c: Ctx, f: (@TA("p") Id) -> @TA("r") Id, s: suspend Id.() -> P2<Id>) {}
context(i: Id) fun withCtx(): Id = i
var mutable: Id = ""
    set(v: Id) { field = v }
fun arr(a: Array<out Id>, ia: Array<P2<Id>>) {}
fun exc(e: RuntimeException, m: HashMap<Id, kotlin.collections.ArrayList<Id>>, c: Comparator<Id>) {}

// A data class's componentN and copy keep its properties' aliases.
data class Data(val id: Id, val ids: Ids?, val p: P2<Id>, val a: @TA("data") Id)

// The results of operators: kotlinc keeps the abbreviation of the
// operator function's return type.
class OpV(val i: Int)
typealias OpW = OpV
typealias OpN = Int
operator fun OpV.plus(o: OpV): OpW = OpV(i + o.i)
operator fun OpV.minus(o: OpV): OpV = OpV(i - o.i)
operator fun OpV.unaryMinus(): OpW = OpV(-i)
operator fun OpV.not(): OpW = this
operator fun OpV.get(k: Int): OpW = this
operator fun OpV.rangeTo(o: OpV): Pair<OpW, OpW> = this to o
operator fun OpV.inc(): OpW = OpV(i + 1)
operator fun OpV.compareTo(o: OpV): OpN = i - o.i
operator fun OpV.contains(o: OpV): Boolean = true
fun opN(): OpN = 1
fun opW(): OpW = OpV(1)
val opPlus = OpV(1) + OpV(2)
val opMinus = opW() - opW()
val opUnary = -OpV(1)
val opNot = !OpV(1)
val opIndex = OpV(1)[0]
val opRange = OpV(1)..OpV(2)
val opCompare = OpV(1) < OpV(2)
val opIn = OpV(1) in OpV(2)
val opBuiltin = opN() + 1
val opBuiltinUnary = -opN()
val opParen = (opW())
val opStr = "a" + opN()
fun opIncs(): List<Any> {
    var v = OpV(1)
    val pre = ++v
    val post = v++
    return listOf(pre, post)
}
val opPre = run { var v = opW(); ++v }
val opPost = run { var v = opW(); v++ }
val opAssign = run { var v = opW(); v += OpV(1); v }
val opPre2 = run { var v = OpV(1); ++v }
val opPost2 = run { var v = OpV(1); v++ }
val opPost3 = run { var v: OpW = OpV(1); v-- }
operator fun OpV.dec(): OpV = OpV(i - 1)
val opPre3 = run { var v: OpW = OpV(1); --v }
class OpBox<T>(val t: T)
operator fun <T> OpBox<T>.plus(o: T): OpBox<T> = this
val opGen = OpBox<OpW>(OpV(1)) + OpV(2)
val opGenArg = OpBox(OpV(1)) + opW()
val opList = listOf<OpW>() + OpV(1)
val opListArg = listOf(opW()) + listOf(OpV(1))
val opMap = mapOf<Id, OpW>() + ("a" to OpV(1))
val opNeg = -opN()
var opVar: OpN = 1
val opVarInc = opVar++
val opNullable: OpW? = null
val opSafe = opNullable?.let { it }
val opSafeCall = opNullable?.plus(OpV(1))
val opSafeAs = (opW() as Any) as? OpW
val opSafeProp = opNullable?.i
val opLabel = run lbl@{ opW() }
val opSafeIndex = opNullable?.get(0)
val opRef = ::opW
fun opTakes(a: OpW, b: Int): OpN = 1
fun <T> opGenFun(t: T): OpW = OpV(1)
val opGenRef: (Int) -> OpW = ::opGenFun
class OpG<T>(val t: T) { fun get(): OpW = OpV(1); val w: T get() = t }
val opMemberRef = OpG<Int>::get

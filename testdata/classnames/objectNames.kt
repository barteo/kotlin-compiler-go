// The classes of object expressions, local classes, lambdas and callable
// references are named as kotlinc's InventNamesForLocalClasses names
// them, whether or not they become classes: numbered in the order they
// are written among those of the same code, a lambda's own code being
// the code around those in it, and a local class after that code.

interface OnNamed { fun name(): String }
interface OnN { fun n(): Any }
open class OnBase(val x: Any)
interface OnDel { fun d(): Int }
interface OnI
open class OnB(val a: Any)

class OnK {
    fun plain(): OnNamed = object : OnNamed { override fun name() = "plain" }

    fun afterLambda(): List<Any> {
        val f = { 1 }
        val g: () -> Int = { 2 }
        val o = object : OnNamed { override fun name() = "after" }
        return listOf(f, g, o)
    }

    fun inRun(): OnNamed = run { object : OnNamed { override fun name() = "run" } }

    fun localInRun(): Any = run {
        class Local : OnNamed { override fun name() = "local" }
        Local()
    }

    fun inLambda(): () -> OnNamed = { object : OnNamed { override fun name() = "lambda" } }

    fun localInLambda(): () -> Any = {
        class Local2
        Local2()
    }

    fun nestedRuns(): OnNamed = run { run { object : OnNamed { override fun name() = "nested" } } }

    fun manyLambdas(xs: List<Int>): OnNamed {
        xs.forEach { println(it) }
        xs.map { it + 1 }.filter { it > 2 }
        val r = Runnable { }
        return object : OnNamed { override fun name() = r.toString() }
    }

    val prop: OnNamed = run { object : OnNamed { override fun name() = "prop" } }

    fun withLocalVal(): OnNamed {
        val x = listOf(1).map { it }
        val named = object : OnNamed { override fun name() = x.toString() }
        return named
    }
}

class OnA(val f: () -> Unit = {}, val o: Any = object {}) : OnBase(object {}), OnDel by object : OnDel { override fun d() = 1 } {
    init { listOf(1).forEach { }; val q = object {} }
    constructor(i: Int) : this({ }, object {}) { val w = object {} }
    val lz by lazy { object : OnN { override fun n() = 1 } }
    var s: Any = 1
        get() = run { object {} }
        set(v) { field = listOf(1).map { object {} } }
    fun defaults(a: Any = object {}, b: () -> Any = { object {} }): Any = a
    fun anonFun(): Any { val g = fun() { }; return object {} }
    fun localFun(): Any {
        fun inner(): Any { listOf(1).forEach { }; return object {} }
        return object {}
    }
    fun destr(): Any { val (a, b) = 1 to 2; listOf(1).forEach { }; return object {} }
    fun whenSubj(x: Any): Any = when (val y = listOf(x).map { it }) { else -> object {} }
    fun sam(e: java.util.concurrent.Executor): Any { e.execute { }; return object {} }
    fun ref(): Any { val r: () -> Unit = ::println; listOf(1).map(Any::toString); return object {} }
    fun objMembers(): Any = object : OnN {
        override fun n(): Any { listOf(1).forEach { }; return object {} }
        val p = object {}
    }
    fun localInLocal(): Any {
        class L1 { fun m(): Any { class L2; return object {} } }
        return L1()
    }
    suspend fun susp(): Any { listOf(1).forEach { }; other(); return object {} }
    suspend fun other() {}
    fun suspLambda(): Any { val s: suspend () -> Unit = { }; listOf(1).forEach { }; return object {} }
    fun nestedLambdaVar(): Any = run { val v = object {}; listOf(1).forEach { val w = object {} }; v }
    companion object { val c = object {}; fun cf(): Any = run { object {} } }
}

enum class OnE(val a: Any) { X(object {}), Y(run { object {} }) { override fun toString() = run { object {} }.toString() } }

interface OnDm { fun dm(): Any = run { object {} } }

val Int.onExt: Any get() = run { object {} }

fun onTop(): Any {
    listOf(1).forEach { }
    return object {}
}

fun onTopLocal(): Any = listOf(1).map { class InMap; InMap() }

fun onTopDefault(a: () -> Any = { object {} }) = a

suspend fun onS0() {}
suspend fun onTail(): Any { listOf(1).forEach { }; onS0(); return object {} }
fun onSuperArgs(): Any = object : OnB(object {}) { val q = object {} }
fun onSuperLambda(): Any = object : OnB({ 1 }) { }
fun onLoops(): Any {
    for (x in listOf(1).map { it }) { val o = object {} }
    val (a, b) = listOf(1).map { it } to 2
    val c = try { listOf(1).map { it } } catch (e: Exception) { object {} }
    return object {}
}
fun onAnon(): Any { val f = fun(): Any { return object {} }
    return f }
fun onSam(): Any { val r = Runnable { object {} }; return r }
fun onNestedObj(): Any = object { fun m(): Any = object : OnI { val z = { object {} } } }
class OnC {
    inner class In { fun m(): Any = object {} }
    fun loc(): Any { class L { inner class LI { fun m(): Any = object {} } }; return L() }
}
fun onLocalSuper(): Any { class L(val p: Any = object {}) : OnB(object {}), OnI by object : OnI {} { val q = object {} }; return object {} }
fun onObjDel(): Any = object : OnI by object : OnI {} { }

class OnLazy {
    val a by lazy { object {} }
    val b: Any by lazy { listOf(1).forEach { }; object {} }
    fun loc(): Any { val l by lazy { object {} }; return l }
    fun loc2(): Any { listOf(1).forEach { }; val l by lazy { object {} }; return object {} }
    val f by run { lazy { object {} } }
}
val onTp by lazy { object {} }

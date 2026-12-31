// The mutability a local variable's type keeps from its initializer, a
// var's after its assignments too; that of a lambda's receiver or
// parameter, judged as an implicit receiver; of the receiver of an
// indexed assignment; and of a Java parameter, @Mutable, which a
// read-only argument or an override's parameter doesn't fit, and
// @Unmodifiable, which an override's mutable parameter doesn't.
fun locals(c: Boolean) {
    val l = M.list()
    l.add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    l.iterator()
    val m = M.map()
    m.put("a", "b") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    m["a"] = "b" // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val q = l
    q.clear() // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    var v = M.list()
    v = mutableListOf()
    v.add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    var w = M.list()
    if (c) w = mutableListOf()
    w.add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val y: MutableList<String> = M.list() // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    y.add("")
}

fun receivers() {
    with(M.list()) { add("") } // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.list().apply { add("") } // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.list().let { it.add("") } // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    with(M.list()) { size }
    M.list()[0] = "" // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.map()["k"] = "v" // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.list()[0]
}

fun params() {
    M.takeMut(listOf("")) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.takeMut(mutableListOf(""))
    M.takeRo(mutableListOf(""))
    M.takeRo(listOf(""))
}

class O1 : M() { override fun over(l: List<String>) {} } // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
class O2 : M() { override fun over(l: MutableList<String>) {} }
class O3 : M() { override fun overRo(l: MutableList<String>) {} } // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
class O4 : M() { override fun overRo(l: List<String>) {} }

// A property's type and a function's result inferred from such a value;
// one asserted not null, or read by a safe call; and the value of an
// if, a when or a try whose branches agree.
val top = M.list()
fun inferred() = M.list()
class P { val p = M.list(); fun h() { p.add("") } } // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS

fun values(c: Boolean, n: Int) {
    top.add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    inferred().add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.list()!!.add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    M.list()?.add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    (if (c) M.list() else M.list()).add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    (if (c) M.list() else mutableListOf()).add("")
    (when (n) { 1 -> M.list() else -> M.list() }).add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    (try { M.list() } catch (e: Exception) { M.list() }).add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    (M.list() as MutableList<String>).add("")
    M.list().removeAll { true } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

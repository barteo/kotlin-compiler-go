// The values nullable by androidx's RecentlyNullable, which only warns,
// passed for a parameter of a type parameter's type, T, where the call
// fixes T to a Kotlin type that isn't nullable, or passed where a
// generic type whose type argument isn't nullable is expected.
fun <T> one(a: T): T = a
fun <T> two(a: T, b: T): T = a
fun <T : Comparable<T>> big(a: T, b: T): T = a
fun <T : Comparable<T>> cmp(a: T): T = a
fun <T : CharSequence> cs(a: T): T = a

class Inv<T>(var t: T) {
    fun put(v: T) {}
    operator fun get(k: T): Int = 0
    operator fun set(k: T, v: T) {}
}

class Out<out T>(val t: T)

fun takeS(s: String) {}
fun takeL(l: List<String>) {}
fun takeInv(i: Inv<String>) {}

// A class's type parameter, which the receiver's type gives.
fun members(list: MutableList<String>, map: MutableMap<String, String>, inv: Inv<String>, sink: MutableList<in String>) {
    list.add(J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    map.put("a", J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    inv.put(J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    inv.t = J.nullable() // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    sink.add(J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    with(list) { add(J.nullable()) } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    list.apply { add(J.nullable()) } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val built: List<String> = buildList { add(""); add(J.nullable()) } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    list.add(J.plain())
    map.put("a", J.plain())
}

fun indexed(map: MutableMap<String, String>, inv: Inv<String>, list: MutableList<String>) {
    map["b"] = J.nullable() // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    map[J.nullable()] = "x" // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val g = map[J.nullable()] // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    inv[J.nullable()] = "a" // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    inv["a"] = J.nullable() // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    list[0] = J.nullable() // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    map += "a" to J.nullable()
    map["c"] = J.plain()
}

// A function's own type parameter, which K2 fixes to String where the
// expected type, an invariant argument or a bound that takes it in says
// so, and the values that give it, String! and String, don't keep the
// nullability for warnings of the one.
fun inferred(): String {
    val a: String = two(J.nullable(), "a") // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    var b: String = ""
    b = two(J.nullable(), "a") // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val c = maxOf(J.nullable(), "a") // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val d: String? = maxOf(J.nullable(), "a") // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    takeS(big(J.nullable(), "a")) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val e: Inv<String> = Inv(J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    takeInv(Inv(J.nullable())) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val f: String = two(one(J.nullable()), "a") // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    // Not as another call's argument, nor where the expected type isn't
    // the values' own, nor a vararg's.
    takeS(two(J.nullable(), "a"))
    val g: CharSequence = two(J.nullable(), "a")
    val h: String? = two(J.nullable(), "a")
    val i: Any = two(J.nullable(), "a")
    val j = two(J.nullable(), "a").length
    val k = Inv(J.nullable())
    val l: Set<String> = setOf(J.nullable(), "b")
    val m: MutableList<String> = mutableListOf(J.nullable())
    val n: Array<String> = arrayOf(J.nullable())
    val o: String = two(J.plain(), "a")
    return two(J.nullable(), "a") // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

fun exprBody(): String = two(J.nullable(), "a") // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS

// The values the call's result has a type for warnings of: its type
// parameter's only value is nullable for warnings, or all of them are.
fun results() {
    val a: String = one(J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val b: String = two(J.nullable(), J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val c: String = cs(J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val d: String = listOf(1).fold(J.nullable()) { acc, _ -> acc } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    takeS(one(J.nullable())) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

// A generic value whose type argument in an out position is nullable
// for warnings, judged as a whole.
fun wholes(): List<String> {
    val a: Pair<String, Int> = Pair(J.nullable(), 1) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val b: Pair<String, Int> = J.nullable() to 1 // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val c: Out<String> = Out(J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val d: Lazy<String> = lazy { J.nullable() } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val e: List<String> = listOf(J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val f: Map<String, String> = mapOf("a" to J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    takeL(listOf(J.nullable())) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    var g: Pair<String, Int> = Pair("", 1)
    g = Pair(J.nullable(), 1) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val h: List<String?> = listOf(J.nullable())
    val i: Any = Pair(J.nullable(), 1)
    val j: List<String> = listOf(J.nullable(), "a")
    val k: List<String> = listOf(J.plain())
    val l: List<String> = listOf(*arrayOf(J.nullable())) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val m: Map<String, String> = mapOf(J.nullable() to "a") // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val n: Sequence<String> = sequenceOf(J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val o: Lazy<String> = lazy(LazyThreadSafetyMode.NONE) { J.nullable() } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val p: Pair<String, String> = Pair("a", one(J.nullable())) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    return listOf(J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

fun pair(): Pair<String, Int> = Pair(J.nullable(), 1) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS

// Any's members, which K2 resolves on a platform type, and the bounds of
// the type arguments a call infers that name their type parameters.
fun receivers() {
    J.nullable().toString() // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.nullable().hashCode() // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.nullable().equals("a") // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.nullable() == "a"
    J.plain().toString()
    listOf(J.nullable()).sorted() // WARNING UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS
    cmp(J.nullable()) // WARNING UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS
    cs(J.nullable())
    listOf(J.plain()).sorted()
}

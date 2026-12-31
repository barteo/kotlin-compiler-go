// The values that a function, a getter or a lambda returns, and the
// receivers that a lambda with a receiver and a destructuring declaration
// take, judged by androidx's RecentlyNullable, which only warns.
operator fun J.Pair.component2(): Int = 1

fun block(): String {
    return J.nullable() // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

fun early(b: Boolean): String {
    if (b) return J.nullable() // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    return J.notNull()
}

fun nullableResult(): String? {
    return J.nullable()
}

// Not through an if, a when or a try, whose type has no nullability of
// the annotations.
fun branches(b: Boolean): String {
    return if (b) J.nullable() else ""
}

class Holder {
    val block: String
        get() { return J.nullable() } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val expr: String get() = J.nullable() // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val inferred get() = J.nullable()

    fun local(): Int {
        fun inner(): String { return J.nullable() } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
        return inner().length
    }
}

fun takeS(f: () -> String) = f()
fun takeU(f: () -> Unit) = f()
fun takeN(f: () -> String?) = f()

fun lambdas(l: List<Int>) {
    val f: () -> String = { J.nullable() } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val a: () -> Any = { J.nullable() } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val labeled: () -> String = l@{ return@l J.nullable() } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val branch: (Int) -> String = { if (it > 0) J.nullable() else "" }
    takeS { J.nullable() } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    takeS(fun() = J.nullable()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    takeS(fun(): String { return J.nullable() }) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    run<String> { J.nullable() } // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    // Coerced to Unit, or of a type null is of, or inferred from it.
    takeU { J.nullable() }
    takeN { J.nullable() }
    l.map { J.nullable() }
    l.forEach { J.nullable() }
    println(f() + a() + labeled() + branch(1))
}

fun String.ext(): Int = length

fun receivers() {
    with(J.nullable()) { length } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    with(J.nullable()) { this.length } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    with(J.nullable()) { substring(1) } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    with(J.nullable()) { ext() } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.nullable().run { plus("") } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.nullable().apply { length } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.nullable().let { it.length } // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.nullable() + "" // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

fun destructure() {
    // At each entry, whose componentN() takes the value.
    val (a, b) = J.nullablePair() // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    println(a + b)
}

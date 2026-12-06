// kotlinc: -Xjspecify-annotations=warn
// The arguments for parameters of type parameters' types in null-marked
// methods, by the projections of the receiver's type arguments, and the
// nullability annotations inside parameters' types.

fun projections(
    w: U<*, *, *, *>,
    uo: U<String, out String, in String, String>,
    m: M<*>,
    mo: M<out String?>, // WARNING UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS
    mi: M<in String>,
) {
    w.t(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    w.n(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    w.x(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    uo.o(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    uo.n(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    w.e(null)
    m.e(null) // WARNING UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS
    m.e3( // WARNING UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS
        null, // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    )
    m.t(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    m.tu(null)
    mo.t(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    mi.t(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

fun inside(
    w: W, a: List<String>, b: List<String?>, e2: MutableList<String>,
    m1: Map<String, List<String>>, m2: Map<String, List<String?>?>, m3: Map<String?, List<String?>?>,
    c1: Comparator<String>, c2: Comparator<String?>, c3: Comparator<Any>, e1: Collection<String?>,
) {
    w.list(a); w.list(b); w.list(e2)
    w.list2(a)
    w.list2(b) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    w.map(m1); w.map(m2)
    w.map(m3) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    w.unspec(a); w.unspec(b)
    w.arr(arrayOf("")); w.arr(arrayOf(null))
    w.sup(c2)
    w.sup(c1) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    w.sup(c3) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    w.ext(e1); w.ext(a)
}

// A when's subject declared of a type null isn't of.
fun whenSubject() = when (val s: String = W.maybe()) { // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    "a" -> 1
    else -> s.length
}

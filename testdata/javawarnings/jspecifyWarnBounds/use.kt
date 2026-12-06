// kotlinc: -Xjspecify-annotations=warn
// The bounds of jSpecify's type parameters at report level warn: in
// null-marked code, a use of T whose bound isn't annotated nullable or
// unspecified is T & Any for warnings, and a type argument that null is of
// is not within its bound.

fun test(
    b: B<String, String, String, String>,
    c: B<String?, String?, String?, String?>, // WARNING UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS
    s: String?,
) {
    b.foo(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    b.n(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    b.u(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    c.foo(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    c.n(null)
    c.u(null)
    c.s(s) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    b.bar( // WARNING UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS
        null, // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    )
    b.bar<
        String?, // WARNING UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS
    >(
        s, // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    )
    b.bar("")
    b.nbar(null)
    b.nbar<String?>(null)
}

fun <U, V : Any> generic(b: B<U, U, U, String>, d: B<V, V, V, String>) { // WARNING UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS
    b.bar<U>(null!!) // WARNING UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS
    d.bar<V>(null!!)
}

fun self(ak: AK, akn: AKN) {
    ak.foo(ak)
    ak.foo(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    akn.foo(null)
}

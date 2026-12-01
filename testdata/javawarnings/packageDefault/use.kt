// A default of a package-info.java applies to its classes' members, and
// to those of the classes nested in them.
import lib.P

fun use(p: P, n: String?) {
    p.take(n, n) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    p.take("", null)
    p.result().length
    p.result()!!.length
    P.Nested().take(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

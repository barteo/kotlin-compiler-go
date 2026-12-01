// androidx's RecentlyNonNull and RecentlyNullable, which the Android SDK's
// classes are annotated with, only warn.
fun use(a: A<String>, a1: A<String?>) {
    a.foo("").length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.foo(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.bar().length
    a.bar()!!.length // WARNING UNNECESSARY_NOT_NULL_ASSERTION
    a.field.length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a.baz("").length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    a1.baz("")!!.length
    a1.baz(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

fun use(b: Base, s: Sub, t: Same) {
    b.foo(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    b.foo("")!!.length // WARNING UNNECESSARY_NOT_NULL_ASSERTION
    b.equals(null)
    s.foo(null)
    s.foo("").length
    s.foo("")!!.length
    s.bar(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    t.foo(null) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
}

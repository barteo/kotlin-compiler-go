// A Java override without annotations of its own inherits the nullability
// that androidx's Recently annotations give the method it overrides, as
// K2 enhances its types for warnings as it does the others: Sub's and
// Mid's get() may return null, Sub's put takes no null.
fun use(s: Sub, m: Mid, b: Both, o: Own) {
    s.get().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    m.get().length // WARNING RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    s.nn()!!.length // WARNING UNNECESSARY_NOT_NULL_ASSERTION
    s.put(Base().get()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    s.putN(Base().get())
    s.plain().length
    // A result that one of them says isn't null isn't.
    b.get().length
    // Annotated otherwise than what it overrides, as kotlinc merges it.
    o.get().length
    val x: String = s.get() // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    println(x)
}

// A Kotlin override of an inherited one.
open class K : Sub() {
    override fun get(): String? = null
    override fun nn(): String? = null // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
    override fun put(s: String?) {} // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
}

// The warnings kotlinc 2.5.0 reports of the copy() of data classes whose
// primary constructor isn't public, which Kotlin will give the
// constructor's visibility, as TestWarningsDataCopy reads them: each line
// ends with a comment naming the warnings it reports, if any.
@file:Suppress("NOTHING_TO_INLINE")

data class Priv private constructor(val x: Int) { // DATA_CLASS_COPY_VISIBILITY_WILL_BE_CHANGED_WARNING
    fun member() = copy()
    inline fun huh() = copy() // NON_PUBLIC_DATA_COPY_CALL_FROM_PUBLIC_INLINE_WARNING
    private inline fun quiet() = copy()

    companion object {
        fun of() = Priv(1).copy()
    }
}

data class Internal internal constructor(val x: Int) { // DATA_CLASS_COPY_VISIBILITY_WILL_BE_CHANGED_WARNING
    inline fun huh(other: Internal) = other.copy() // NON_PUBLIC_DATA_COPY_CALL_FROM_PUBLIC_INLINE_WARNING
    internal inline fun quiet() = copy()
}

data class Published @PublishedApi internal constructor(val x: Int) { // DATA_CLASS_COPY_VISIBILITY_WILL_BE_CHANGED_WARNING
    inline fun huh() = copy() // NON_PUBLIC_DATA_COPY_CALL_FROM_PUBLIC_INLINE_WARNING
}

@ConsistentCopyVisibility
data class Consistent private constructor(val x: Int) {
    fun member() = copy()
}

@ExposedCopyVisibility
data class Exposed private constructor(val x: Int) {
    companion object {
        fun of() = Exposed(1)
    }
}

data class Generic<A, B : CharSequence> private constructor(val a: A, val b: B) { // DATA_CLASS_COPY_VISIBILITY_WILL_BE_CHANGED_WARNING
    fun copy(a: B, b: A) = b to a
}

data class Public(val x: Int)

fun use(p: Priv, e: Exposed, g: Generic<Int, String>, i: Internal, q: Public) {
    p.copy() // DATA_CLASS_INVISIBLE_COPY_USAGE_WARNING
    e.copy() // DATA_CLASS_INVISIBLE_COPY_USAGE_WARNING
    g.copy() // DATA_CLASS_INVISIBLE_COPY_USAGE_WARNING
    g.copy("", 1)
    i.copy()
    q.copy()
    val ref = p::copy // DATA_CLASS_INVISIBLE_COPY_USAGE_WARNING
    println(ref(1))
}

fun Priv.ext() = copy() // DATA_CLASS_INVISIBLE_COPY_USAGE_WARNING

fun local() {
    data class Local private constructor(val x: Int) { // DATA_CLASS_COPY_VISIBILITY_WILL_BE_CHANGED_WARNING
        fun again() = copy()
    }
}

@ConsistentCopyVisibility // REDUNDANT_ANNOTATION
data class PublicConsistent(val x: Int)

@kotlin.ExposedCopyVisibility // REDUNDANT_ANNOTATION
data class PublicExposed public constructor(val x: Int)

@Suppress("REDUNDANT_ANNOTATION")
@ConsistentCopyVisibility
data class QuietConsistent(val x: Int)

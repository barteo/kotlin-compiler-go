// Local extension functions whose receiver types are annotated or in
// parentheses, which a statement starting with fun can also be an
// anonymous function's.

@Target(AnnotationTarget.TYPE)
annotation class TA

@Target(AnnotationTarget.TYPE)
annotation class Named(val name: String)

@Target(AnnotationTarget.VALUE_PARAMETER)
annotation class RA

fun annotated(a: Int, b: String): String {
    fun @TA String.inner(x: @TA String): @TA String = this + x + a + b
    fun @Named("n") String.named() = "named:$this"
    fun @receiver:RA String.target() = "target:$this"
    fun @TA String?.orEmpty2() = this ?: "empty"
    infix fun @TA String.join(o: String) = "$this+$o"
    fun <T> @TA List<T>.second() = this[1]
    L@ fun @TA Int.twice(): Int {
        if (this < 0) return@L 0
        return this * 2
    }
    val anon = fun @TA String.(n: Int) = length + n
    return listOf(
        "r".inner("q"), "s".named(), "t".target(), null.orEmpty2(), "u" join "v",
        listOf(1, 2).second().toString(), 21.twice().toString(), (-1).twice().toString(), "abc".anon(1).toString(),
    ).joinToString()
}

fun parenthesized(): String {
    fun (String).p1() = "p1$this"
    fun (Int.() -> Int).p3() = this(1)
    fun (String)?.p4() = "p4$this"
    val anon = fun (String).(): Int = length
    val anon2 = fun (s: String): Int = s.length
    return "a".p1() + { i: Int -> i + 1 }.p3() + null.p4() + "xyz".anon() + anon2("ab")
}

fun main() {
    println(annotated(1, "b"))
    println(parenthesized())
}

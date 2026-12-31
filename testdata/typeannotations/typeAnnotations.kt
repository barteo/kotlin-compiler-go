// Type annotations that kotlinc writes under -Xemit-jvm-type-annotations,
// and those of type parameters, which it writes without the option.
package typeannotations

@Target(AnnotationTarget.TYPE, AnnotationTarget.TYPE_PARAMETER)
@Retention(AnnotationRetention.RUNTIME)
annotation class TA

suspend fun sus(x: @TA String, y: List<@TA Int>): @TA String = x
fun <@TA T> local(): Int {
    fun <@TA U> inner(u: @TA U): @TA String = u.toString()
    return inner(1).length
}
val @TA String.ext: @TA Int get() = length
var @TA StringBuilder.extVar: @TA String
    get() = toString()
    set(v: @TA String) { append(v) }
enum class E(val p: @TA String) { A("a") }
@JvmInline value class V(val s: @TA String)
class C(val v: @TA V)
fun takesV(v: @TA V): @TA V = v
fun normal(x: @TA String): @TA String = x
fun outer(a: Int, b: String): Int {
    fun inner(x: @TA String): @TA String = x + a + b
    return inner("q").length
}
fun localClass(): Any {
    class L<@TA T>(val t: T)
    return L(1)
}

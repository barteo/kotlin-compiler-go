// The warnings kotlinc 2.5.0 reports of the extensions below, as
// TestWarningsShadow reads them: each line ends with a comment naming the
// warnings it reports, if any.
interface T1 { fun test1() {} }
fun T1.test1() {} // EXTENSION_SHADOWED_BY_MEMBER
interface T2 { fun test2(x: String) {} }
fun T2.test2(x: Any) {}
interface T3 { fun test3(x: Any) {} }
fun T3.test3(x: String) {} // EXTENSION_SHADOWED_BY_MEMBER
fun <T : Any?> T3.test3(x: T) {}
fun T3.test3(y: String, z: Int = 1) {}
interface T4 { fun <T> test4(x: T) {} }
fun T4.test4(x: String) {}
interface T5 { fun <T> test5(x: T) {} }
fun <T : Number> T5.test5(x: T) {} // EXTENSION_SHADOWED_BY_MEMBER
interface T6 { fun <T : List<Any>> test6(x: T) {} }
fun <T : Set<Any>> T6.test6(x: T) {}
interface T7 { fun test7(); fun test7b() }
fun T7?.test7() {}
typealias NT7 = T7?
fun NT7.test7b() {}
interface T9 { fun t9() }
typealias AT9 = T9
fun AT9.t9() {} // EXTENSION_SHADOWED_BY_MEMBER
interface T8 { fun f(x: Int); fun g(x: Int = 1); fun h(vararg x: Int); fun i(x: Int) }
fun T8.f(y: Int) {}
fun T8.g(x: Int) {} // EXTENSION_SHADOWED_BY_MEMBER
fun T8.h(x: Int) {}
fun T8.i(x: Int = 2) {}
fun T8.f(x: Int?) {}
fun T8.f(x: Nothing) {} // EXTENSION_SHADOWED_BY_MEMBER
open class Box<T> { fun put(x: T) {}; val v: T? = null; fun get(): T? = null }
fun Box<String>.put(x: String) {}
fun <T> Box<T>.put(x: T) {}
fun Box<String>.get() = "" // EXTENSION_SHADOWED_BY_MEMBER
val Box<Int>.v: Int get() = 1 // EXTENSION_SHADOWED_BY_MEMBER
class SBox : Box<String>()
fun SBox.put(x: String) {} // EXTENSION_SHADOWED_BY_MEMBER
fun SBox.put(x: CharSequence) {}
fun SBox.get(): String? = null // EXTENSION_SHADOWED_BY_MEMBER
data class D(val x: Int, private val y: Int) { internal fun ii() {}; protected fun pp() {}; private fun qq() {} }
fun D.component1() = 42 // EXTENSION_SHADOWED_BY_MEMBER
fun D.component2() = 42
fun D.copy(x: Int) = this
fun D.copy(x: Int, y: Int) = this // EXTENSION_SHADOWED_BY_MEMBER
fun D.ii() {} // EXTENSION_SHADOWED_BY_MEMBER
fun D.pp() {}
fun D.qq() {}
val D.x: Int get() = 1 // EXTENSION_SHADOWED_BY_MEMBER
val D.y: Int get() = 1
fun Any.toString() = "" // EXTENSION_SHADOWED_BY_MEMBER
fun String.hashCode() = 1 // EXTENSION_SHADOWED_BY_MEMBER
fun Int.equals(other: Any?) = true // EXTENSION_SHADOWED_BY_MEMBER
fun Short.equals(x: Any?) = true
infix fun Long.equals(other: Any?) = true
fun T1.toString() = "" // EXTENSION_SHADOWED_BY_MEMBER
fun T1.hashCode(x: Int) = 1
interface IBase { fun foo(); val bar: Int }
object Impl : IBase { override fun foo() {}; override val bar: Int get() = 42 }
object Del : IBase by Impl
fun Del.foo() {} // EXTENSION_SHADOWED_BY_MEMBER
val Del.bar: Int get() = 42 // EXTENSION_SHADOWED_BY_MEMBER
interface Inv { operator fun invoke(); operator fun invoke(s: String); fun invoke(i: Int) }
class HasInv(val w: Inv) { val n: Int = 0 }
fun HasInv.w() {} // EXTENSION_FUNCTION_SHADOWED_BY_MEMBER_PROPERTY_WITH_INVOKE
fun HasInv.w(s: String) {} // EXTENSION_FUNCTION_SHADOWED_BY_MEMBER_PROPERTY_WITH_INVOKE
fun HasInv.w(i: Int) {}
fun HasInv.n() {}
interface Op { fun invoke(); operator fun invoke(i: Int): Int; infix fun bar(i: Int): Int; fun baz(i: Int): Int }
operator fun Op.invoke() {}
operator fun Op.invoke(i: Int) = i // EXTENSION_SHADOWED_BY_MEMBER
infix fun Op.bar(i: Int) = i // EXTENSION_SHADOWED_BY_MEMBER
infix fun Op.baz(i: Int) = i
class Host {
    fun T1.test1() {} // EXTENSION_SHADOWED_BY_MEMBER
    val Box<Int>.v: Int get() = 1 // EXTENSION_SHADOWED_BY_MEMBER
    fun Int.foo() {}
}
fun Host.foo() {}
fun outer() {
    fun T1.test1() {} // EXTENSION_SHADOWED_BY_MEMBER
}
class Hid { @Deprecated("", level = DeprecationLevel.HIDDEN) fun h() {}; @Deprecated("") fun d() {} }
fun Hid.h() {}
fun Hid.d() {} // EXTENSION_SHADOWED_BY_MEMBER
enum class E { A }
val E.name: String get() = "" // EXTENSION_SHADOWED_BY_MEMBER
val Pair<Int, Int>.first: Int get() = 1 // EXTENSION_SHADOWED_BY_MEMBER
fun Pair<Int, Int>.component1() = 1 // EXTENSION_SHADOWED_BY_MEMBER
fun List<Int>.size() = 1
fun StringBuilder.length() = 1
fun <T> Box<T>.get(): T? = null
abstract class Abs<A> { abstract fun m(a: A) }
class Conc : Abs<Int>() { override fun m(a: Int) {} }
fun Conc.m(a: Int) {} // EXTENSION_SHADOWED_BY_MEMBER
fun <A> Abs<A>.m(a: A) {}
open class G2<X> { fun <Y : X> gm(y: Y) {} }
fun <Y : Number> G2<Number>.gm(y: Y) {}
fun <Y : String> G2<Number>.gm(y: Y) {} // FINAL_UPPER_BOUND
val IntArray.size: Int get() = 0 // EXTENSION_SHADOWED_BY_MEMBER
val String.length: Int get() = 0 // EXTENSION_SHADOWED_BY_MEMBER
val List<Int>.length: Int get() = 0
operator fun Int.rem(other: Int): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
operator fun Long.plus(other: Byte): Long = 0 // EXTENSION_SHADOWED_BY_MEMBER
operator fun Char.minus(other: Char): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
operator fun Char.plus(other: Char): Int = 0
operator fun Int.rem(x: Long): Long = 0
infix fun Int.minus(other: Int): Int = 0
operator fun Int.minus(other: String): Int = 0
operator fun Double.unaryMinus(): Double = 0.0 // EXTENSION_SHADOWED_BY_MEMBER
// The members of Java classes: one without parameters, as a Java
// method's parameter names aren't stable, and fields, but not getters.
fun java.io.File.isFile(): Boolean = true // EXTENSION_SHADOWED_BY_MEMBER
fun java.io.File.renameTo(dest: java.io.File): Boolean = false
val java.io.File.name: String get() = ""
fun Thread.start() {} // EXTENSION_SHADOWED_BY_MEMBER
infix fun Thread.join(millis: Long) {}
context(x: Int) fun Thread.isAlive(): Boolean = true // EXTENSION_SHADOWED_BY_MEMBER
fun Thread.isAlive(vararg x: Int): Boolean = true
val Thread.priority: Int get() = 0
fun Runnable.run() {} // EXTENSION_SHADOWED_BY_MEMBER
fun StringBuilder.append(s: String): StringBuilder = this
fun StringBuilder.reverse(): StringBuilder = this // EXTENSION_SHADOWED_BY_MEMBER
fun java.util.Optional<String>.get(): String = "" // EXTENSION_SHADOWED_BY_MEMBER
@JvmName("isEmptyT") fun <T> java.util.ArrayList<T>.isEmpty(): Boolean = true
fun java.util.ArrayList<Int>.isEmpty(): Boolean = true // EXTENSION_SHADOWED_BY_MEMBER
fun java.util.ArrayList<Int>.get(index: Int): Int = 0
fun java.util.ArrayList<String>.size(): Int = 1
fun java.util.ArrayList<String>.toString(): String = "" // EXTENSION_SHADOWED_BY_MEMBER
val java.util.ArrayList<String>.size: Int get() = 1 // EXTENSION_SHADOWED_BY_MEMBER
fun java.util.HashMap<String, Int>.keySet(): Set<String> = setOf()
val java.util.HashMap<String, Int>.values: Collection<Int> get() = listOf() // EXTENSION_SHADOWED_BY_MEMBER
val java.util.AbstractMap.SimpleEntry<String, Int>.key: String get() = "" // EXTENSION_SHADOWED_BY_MEMBER
@JvmName("getKeyF") fun java.util.AbstractMap.SimpleEntry<String, Int>.getKey(): String = ""
fun java.util.concurrent.atomic.AtomicInteger.toInt(): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun java.math.BigDecimal.toChar(): Char = 'a' // EXTENSION_SHADOWED_BY_MEMBER
val IllegalStateException.message: String? get() = null // EXTENSION_SHADOWED_BY_MEMBER
val Throwable.localizedMessage: String get() = ""
fun Throwable.fillInStackTrace(): Throwable = this // EXTENSION_SHADOWED_BY_MEMBER
class MyThread : Thread()
fun MyThread.interrupt() {} // EXTENSION_SHADOWED_BY_MEMBER
// The members of Kotlin's built-in classes.
fun String.get(i: Int): Char = 'a'
fun String.compareTo(other: String): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun String.plus(other: Any?): String = "" // EXTENSION_SHADOWED_BY_MEMBER
fun String.subSequence(startIndex: Int, endIndex: Int): CharSequence = "" // EXTENSION_SHADOWED_BY_MEMBER
fun String.chars(): java.util.stream.IntStream = "".chars() // EXTENSION_SHADOWED_BY_MEMBER
fun String.intern(): String = ""
fun String.trim(): String = this
fun StringBuilder.get(index: Int): Char = 'a'
val Throwable.cause: Throwable? get() = null // EXTENSION_SHADOWED_BY_MEMBER
val Map<String, Int>.keys: Set<String> get() = setOf() // EXTENSION_SHADOWED_BY_MEMBER
val Map.Entry<String, Int>.value: Int get() = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun List<Int>.isEmpty(): Boolean = true // EXTENSION_SHADOWED_BY_MEMBER
fun List<Int>.contains(element: Int): Boolean = true
operator fun Iterator<Int>.next(): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun MutableList<Int>.removeAt(index: Int): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun Map<String, Int>.get(key: String): Int? = 0
fun Number.toByte(): Byte = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun Enum<*>.compareTo(other: Nothing): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun Enum<*>.ordinal(): Int = 0
fun Int.toLong(): Long = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun Int.compareTo(other: Int): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun Int.shl(bitCount: Int): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
infix fun Int.and(other: Int): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun Int.inv(): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun Int.rangeUntil(other: Int): IntRange = 0..<other // EXTENSION_SHADOWED_BY_MEMBER
fun Int.mod(other: Int): Int = 0
fun Int.minus(other: Char): Int = 0
fun Long.and(other: Int): Long = 0
fun Byte.and(other: Byte): Byte = 0
fun Byte.rangeTo(other: Long): LongRange = 0L..other // EXTENSION_SHADOWED_BY_MEMBER
fun Double.toChar(): Char = 'a' // EXTENSION_SHADOWED_BY_MEMBER
fun Double.compareTo(other: Float): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun Float.rangeTo(other: Float): ClosedFloatingPointRange<Float> = 0f..other
fun Char.toInt(): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun Char.minus(other: Int): Char = 'a' // EXTENSION_SHADOWED_BY_MEMBER
fun Char.rangeTo(other: Char): CharRange = 'a'..other // EXTENSION_SHADOWED_BY_MEMBER
val Char.code: Int get() = 0
fun Boolean.not(): Boolean = true // EXTENSION_SHADOWED_BY_MEMBER
infix fun Boolean.xor(other: Boolean): Boolean = true // EXTENSION_SHADOWED_BY_MEMBER
fun Boolean.compareTo(other: Boolean): Int = 0 // EXTENSION_SHADOWED_BY_MEMBER
fun IntArray.set(index: Int, value: Int) {} // EXTENSION_SHADOWED_BY_MEMBER
fun BooleanArray.get(index: Int): Boolean = true // EXTENSION_SHADOWED_BY_MEMBER
fun Array<String>.iterator(): Iterator<String> = listOf<String>().iterator() // EXTENSION_SHADOWED_BY_MEMBER
fun Array<String>.set(index: Int, value: String) {}
fun Array<String>.set(index: Int, value: Nothing) {} // EXTENSION_SHADOWED_BY_MEMBER

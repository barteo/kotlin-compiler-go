// The warnings kotlinc 2.5.0 reports of uses of the Java classes Kotlin
// maps to its own, as TestWarningsPlatformClass reads them: each line
// ends with a comment naming the warnings it reports, if any.
import kotlin.reflect.KClass
import java.lang.Integer as JInt // PLATFORM_CLASS_MAPPED_TO_KOTLIN
typealias JI = java.lang.Integer // PLATFORM_CLASS_MAPPED_TO_KOTLIN
typealias JI2 = JI // PLATFORM_CLASS_MAPPED_TO_KOTLIN
typealias JS = java.lang.String // PLATFORM_CLASS_MAPPED_TO_KOTLIN
typealias JL = java.util.List<String> // PLATFORM_CLASS_MAPPED_TO_KOTLIN
typealias L = List<java.lang.Integer> // PLATFORM_CLASS_MAPPED_TO_KOTLIN
typealias M<T> = java.util.List<T> // PLATFORM_CLASS_MAPPED_TO_KOTLIN
typealias II = JInt // PLATFORM_CLASS_MAPPED_TO_KOTLIN
typealias KI = Int
typealias NJ = JI? // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun f1(x: JI2) {} // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun f2(x: L) {}
fun f3(x: M<String>) {} // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun f4(x: JL) {} // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun f5(x: List<JI>) {} // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun f6(x: II) {} // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun f7(x: KI) {}
fun f8(x: NJ) {} // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun f9(x: JO) {} // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun f10(): JS? = null // PLATFORM_CLASS_MAPPED_TO_KOTLIN
class C : JComparable<String> { override fun compareTo(other: String) = 0 } // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun f11(x: Any) = x is JI // PLATFORM_CLASS_MAPPED_TO_KOTLIN
val v1 = JI2::class
val v2 = JI2::class.java // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun <T : Any> foo(k: KClass<T>) {}
fun <T : Any> bar(k: KClass<T>, x: Int) {}
fun baz(k: KClass<*>) {}
val a1 = java.lang.String::class.java // PLATFORM_CLASS_MAPPED_TO_KOTLIN
val a2 = java.lang.Object::class.java // PLATFORM_CLASS_MAPPED_TO_KOTLIN
val a3 = JS::class.java // PLATFORM_CLASS_MAPPED_TO_KOTLIN
val a4 = java.util.List::class.java // PLATFORM_CLASS_MAPPED_TO_KOTLIN
val a5 = java.lang.String::class.simpleName
val a6 = listOf(java.lang.String::class)
fun g1() = foo(java.lang.String::class) // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun g2() = bar(java.util.Map::class, 1) // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun g3() = baz(java.lang.String::class)
val a7 = java.lang.CharSequence::class.javaObjectType // PLATFORM_CLASS_MAPPED_TO_KOTLIN
val a8 = java.lang.Throwable::class.java.name // PLATFORM_CLASS_MAPPED_TO_KOTLIN
val a9 = (java.lang.String::class).java // PLATFORM_CLASS_MAPPED_TO_KOTLIN
fun g4() = java.lang.Iterable::class.let { it }
val a10 = java.lang.Iterable::class

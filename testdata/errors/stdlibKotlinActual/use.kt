// Every use of kotlin-annotations-jvm's KotlinActual in Kotlin, as
// kotlinc's KOTLIN_ACTUAL_ANNOTATION_HAS_NO_EFFECT_IN_KOTLIN, and a
// reference to a Java annotation's constructor, which it hasn't.
import java.lang.annotation.Documented
import kotlin.annotations.jvm.KotlinActual

@KotlinActual // ERROR '@KotlinActual' has no effect in Kotlin
fun foo() {
    val a: KotlinActual = null!! // ERROR '@KotlinActual' has no effect in Kotlin
    val b: (KotlinActual) -> Unit = { x -> } // ERROR '@KotlinActual' has no effect in Kotlin
    val e = KotlinActual::class // ERROR '@KotlinActual' has no effect in Kotlin
    val f = ::KotlinActual // ERROR annotation class cannot be instantiated
    val d = ::Documented // ERROR annotation class cannot be instantiated
}

typealias Duh = KotlinActual // ERROR '@KotlinActual' has no effect in Kotlin

@[KotlinActual] // ERROR '@KotlinActual' has no effect in Kotlin
fun bar() {}

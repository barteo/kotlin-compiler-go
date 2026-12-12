// Inheriting an annotation class through supertypes counts Kotlin's
// annotation classes that a Java class extends, as kotlinc 2.5's CLI
// reports (the markup of kotlinc's inheritFromAnnotationClass2.kt test
// omits these).
interface I : J { // ERROR inheriting an annotation class is prohibited
    override fun foo(): List<String> = throw Exception()
}
abstract class C : I // ERROR inheriting an annotation class is prohibited
class D : JAnnoClass() // ERROR inheriting an annotation class is prohibited

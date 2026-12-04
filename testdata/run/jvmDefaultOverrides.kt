// With -jvm-default=enable, kotlinc's default: a class implementing an
// interface and an interface that overrides its body calls the override,
// a super call to a body inherited through the superclass with other
// type arguments goes through the superclass's bridge, and a body that
// overrides a property with a narrower type is reached through the
// erased getter of the interface it overrides.

interface Base {
    fun foo(): String = 10.toString()
}

interface Over : Base {
    override fun foo() = 30.toString()
}

class Both : Base, Over

interface Gen<T> {
    fun test(p: T): T = p
}

open class GenImpl : Gen<String>

class GenImpl2 : GenImpl() {
    override fun test(p: String): String = super.test(p) + "!"
}

interface AnyResult {
    val result: Any get() = "Fail"
}

interface StrResult : AnyResult {
    override val result: String get() = "OK"
}

abstract class AnyImpl : AnyResult

class StrImpl : AnyImpl(), StrResult

fun main() {
    println(Both().foo())
    println((Both() as Base).foo())
    println(GenImpl2().test("OK"))
    @Suppress("UNCHECKED_CAST")
    println((GenImpl2() as Gen<String>).test("gen"))
    println(GenImpl().test("plain"))
    println((StrImpl() as AnyResult).result)
    println(StrImpl().result.length)
}

// kotlinc: -jvm-default=disable
// Interfaces compiled without JVM default methods: a body that overrides
// a member with another JVM descriptor is reached through the erased
// member too, by the interface's bridge, a default method, and by a
// class's that calls the DefaultImpls body, also where a superclass calls
// the body of the member it overrides.

interface AnyResult {
    val result: Any get() = "Fail"
}

interface StrResult : AnyResult {
    override val result: String get() = "OK"
}

abstract class AnyImpl : AnyResult

class StrImpl : AnyImpl(), StrResult

interface AnyFun {
    fun result(): Any = "Fail"
}

interface StrFun : AnyFun {
    override fun result(): String = "OK"
}

abstract class AnyFunImpl : AnyFun

class StrFunImpl : AnyFunImpl(), StrFun

var log = ""

interface Holder<T> {
    var item: T
        get() = throw IllegalStateException("Fail")
        set(value) {
            throw IllegalStateException("Fail")
        }
}

interface StrHolder : Holder<String> {
    override var item: String
        get() = "OK"
        set(value) {
            log += value
        }
}

abstract class HolderImpl : Holder<String>

class StrHolderImpl : HolderImpl(), StrHolder

interface Base {
    fun foo(): String = 10.toString()
}

interface Over : Base {
    override fun foo() = 30.toString()
}

class Both : Base, Over

fun main() {
    println((StrImpl() as AnyResult).result)
    println(StrImpl().result.length)
    println((StrFunImpl() as AnyFun).result())
    println(StrFunImpl().result().length)
    val h = StrHolderImpl()
    println((h as Holder<String>).item)
    (h as Holder<String>).item = "set"
    h.item = "!"
    println(log)
    println(Both().foo())
    println((Both() as Base).foo())
}

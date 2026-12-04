// The bridges a class gets for interface bodies that another of its
// interfaces overrides, or that it inherits through its superclass's
// interfaces with other type arguments; and those of an interface body
// that overrides a member with another JVM descriptor, in the interface
// and in a class whose superclass calls the body of the member it
// overrides.
package overrides

interface DoBase {
    fun foo(): String = "base"
}

interface DoOver : DoBase {
    override fun foo() = "over"
}

class DoBoth : DoBase, DoOver

interface DoGen<T> {
    fun test(p: T): T = p
}

open class DoGenImpl : DoGen<String>

class DoGenImpl2 : DoGenImpl() {
    override fun test(p: String): String = super.test(p) + "!"
}

interface DoAnyResult {
    val result: Any get() = "Fail"
}

interface DoStrResult : DoAnyResult {
    override val result: String get() = "OK"
}

abstract class DoAnyImpl : DoAnyResult

class DoStrImpl : DoAnyImpl(), DoStrResult

interface DoAnyFun {
    fun result(): Any = "Fail"
}

interface DoStrFun : DoAnyFun {
    override fun result(): String = "OK"
}

abstract class DoAnyFunImpl : DoAnyFun

class DoStrFunImpl : DoAnyFunImpl(), DoStrFun

interface DoHolder<T> {
    var item: T
        get() = throw IllegalStateException()
        set(value) {}
}

interface DoStrHolder : DoHolder<String> {
    override var item: String
        get() = "OK"
        set(value) {}
}

abstract class DoHolderImpl : DoHolder<String>

class DoStrHolderImpl : DoHolderImpl(), DoStrHolder

interface DoAbstractStr : DoAnyResult {
    override val result: String
}

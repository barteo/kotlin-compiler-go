// The bridges a class gets for interface bodies that another of its
// interfaces overrides, or that it inherits through its superclass's
// interfaces with other type arguments.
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

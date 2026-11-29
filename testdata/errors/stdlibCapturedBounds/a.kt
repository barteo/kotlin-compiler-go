// Type arguments out of their bounds that K2 doesn't report, besides the
// ones it does. A KClass<T & Any>'s T for the KClass<out F> of f::class is
// the capture of out F: stored, its Class<out F> is a valid argument of
// Enum.valueOf, while passed directly, the capture of a capture isn't
// (KT-79864). A Java Foo<L>'s supertype is Bar<L!>, so a Foo<out Number?>
// is a Bar<Number!>, within T : Any. An interface still inherits from the
// class it can't have as a superclass. A context argument fits the
// bound of its type parameter.
import kotlin.reflect.KClass

val <T> KClass<T & Any>.myJava: Class<T> get() = null!!

fun <F : Enum<*>> field(defValue: F) {
    val tmp = defValue::class.myJava
    java.lang.Enum.valueOf(tmp, "str")
    java.lang.Enum.valueOf(defValue::class.myJava, "str") // ERROR argument type mismatch
}

fun <T : Any> Bar<T>.foo(): T = null!!
open class Bar<out K>(val x: K)

fun javaCapture(x: Foo<out Number?>, w: Foo<Number?>) {
    val a: Number = x.foo()
    val b: Number = x.x
    w.foo() // ERROR inferred type Number? of type parameter 'T' is not a subtype of Any
}

open class Out<out T>
open class A {
    open fun foo() {}
}
interface X : Out<String> // ERROR an interface cannot inherit from a class
interface ATrait : A { // ERROR an interface cannot inherit from a class
    override fun foo() {
        super<A>.foo() // ERROR superclass is not accessible from an interface
    }
}

abstract class Base<E> {
    fun <D : Out<E>> f(t: MutableList<D>, e: MutableList<E>) {}
}
class C : Base<CharSequence>()

fun interfaceSuper(list: MutableList<X>, s: MutableList<CharSequence>) {
    C().f(list, s)
}

interface Ctx
context(t: T)
fun <T : Ctx> ctx() = t

object NotCtx {
    class Nested {
        fun get() = ctx() // ERROR no context argument
    }
}

// Overrides whose bridges declare the checked exceptions of the
// overridden function's @Throws, or else the override's own; the
// lists aren't merged.
import l.*
import java.io.IOException
import java.util.concurrent.Callable

// The overridden function's.
class A : I<String> { override fun f(t: String): String = t }

class B : I<String> { @Throws(IOException::class) override fun f(t: String): String = t }

// The override's, when the overridden function has no @Throws.
class C : J<String> { @Throws(IOException::class) override fun g(t: String): String = t }

// The overridden function's win.
class D : I<String> { @Throws(Exception::class, Error::class) override fun f(t: String): String = t }

// The first overridden function's, by supertype.
class E : K<String>, I<String> { override fun f(t: String): String = t }

class E2 : I<String>, K<String> { override fun f(t: String): String = t }

// @Throws() hides the override's.
class Emp : Empty<String> { @Throws(Error::class) override fun f(t: String): String = t }

class F : Base<String>() { override fun h(t: String): String = t }

class GS : GenMid<String>() { override fun g(t: String): String = t }

class GS2 : GenMid<String>() { @Throws(Error::class) override fun g(t: String): String = t }

// A Java method's throws clause isn't a @Throws.
class G : Callable<String> { override fun call(): String = "" }

class G2 : Callable<String> { @Throws(Error::class) override fun call(): String = "" }

class H : S<String> { override suspend fun s(t: String): String = t }

// A fake override, the superclass's function, implements the interface's:
// its bridge has the interface function's, or else the superclass's.
class FO : Impl(), I<String>

class FO3 : Impl2(), J<String>

// The bridge of Sub.g is J.g's, whose erasure differs: Mid.g's is Sub.g's.
class Sub : Mid() { override fun g(t: String): String = t }

class VC : VI<V> { override fun v(t: V): V = t }

class Del(i: I<String>) : I<String> by i

// A special bridge has the override's.
class Coll : AbstractList<String>() {
    override val size get() = 0
    override fun get(index: Int) = ""
    @Throws(IOException::class) override fun contains(element: String) = false
    override fun indexOf(element: String) = -1
}

abstract class Gen<T> : I<T>

class GenImpl : Gen<String>() { override fun f(t: String): String = t }

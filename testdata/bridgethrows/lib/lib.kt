// The supertypes of app.kt, whose overrides get bridges: compiled with
// app.kt, or before it to a class directory of the class path, where
// @Throws, SOURCE-retained, leaves only the methods' Exceptions.
package l

import java.io.IOException

interface I<T> {
    @Throws(IOException::class)
    fun f(t: T): Any
}

interface J<T> {
    fun g(t: T): Any
}

interface K<T> {
    @Throws(IllegalStateException::class, IOException::class)
    fun f(t: T): Any
}

// @Throws() declares nothing, but is a @Throws all the same.
interface Empty<T> {
    @Throws
    fun f(t: T): Any
}

abstract class Base<T> {
    @Throws(IOException::class)
    abstract fun h(t: T): Any
}

open class GenMid<T> {
    @Throws(IOException::class)
    open fun g(t: T): Any = t as Any
}

interface S<T> {
    @Throws(IOException::class)
    suspend fun s(t: T): Any
}

open class Impl {
    @Throws(IOException::class)
    open fun f(t: String): String = t
}

open class Impl2 {
    @Throws(IOException::class)
    open fun g(t: String): String = t
}

open class Mid : J<String> {
    @Throws(IOException::class)
    override fun g(t: String): String = t
}

@JvmInline
value class V(val s: String)

interface VI<T> {
    @Throws(IOException::class)
    fun v(t: T): Any
}

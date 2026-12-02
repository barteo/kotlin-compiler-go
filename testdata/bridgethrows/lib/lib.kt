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

// Accessors: @Throws on a getter or setter, or @get:/@set:Throws on the
// property.
interface P<T> {
    val x: T @Throws(IOException::class) get
}

interface Q<T> {
    var y: T
        @Throws(IOException::class) get
        @Throws(IOException::class) set
}

interface R<T> {
    @get:Throws(IOException::class) @set:Throws(IllegalStateException::class)
    var z: T
}

interface E0<T> {
    val e: T @Throws get
}

interface Pl<T> {
    val w: T
}

abstract class AB<T> {
    @get:Throws(IOException::class)
    abstract val a: T
}

open class OC {
    open val o: String @Throws(IOException::class) get() = ""
}

interface X<T> {
    val T.ext: T @Throws(IOException::class) get
}

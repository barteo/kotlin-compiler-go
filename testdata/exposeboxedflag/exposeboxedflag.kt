// -Xjvm-expose-boxed: each declaration that @JvmExposeBoxed could expose
// is exposed, with no annotation; those it can't (private, open,
// abstract, suspend, @JvmSynthetic, top-level returning a value class
// alone, @JvmName-unmangled) are left as they are, without errors.
@file:OptIn(ExperimentalStdlibApi::class)

@JvmInline
value class FbCode(val code: String)

@JvmInline
value class FbId(val id: Int) {
    constructor(s: String) : this(s.length)

    val twice: Int get() = id * 2
    fun plus(other: FbId): FbId = FbId(id + other.id)
}

fun fbLength(c: FbCode): Int = c.code.length

fun fbCreate(): FbCode = FbCode("c")

fun FbCode.fbExt(n: Int): FbCode = FbCode(code.repeat(n))

val fbTop: FbCode get() = FbCode("top")

var fbVar: FbId = FbId(1)

@JvmName("fbNamed")
fun fbNamedTop(c: FbCode): Int = c.code.length

private fun fbPrivate(c: FbCode): Int = c.code.length

@JvmSynthetic
fun fbSynthetic(c: FbCode): Int = c.code.length

suspend fun fbSuspend(c: FbCode): Int = c.code.length

inline fun <reified T> fbReified(c: FbCode): String = c.code + T::class.java.name

class FbHolder(val code: FbCode, var id: FbId) {
    constructor(s: String) : this(FbCode(s), FbId(1))

    fun rename(c: FbCode): FbHolder = FbHolder(c, id)
    fun same(): FbCode = code

    @JvmName("renamedSame")
    fun same2(): FbCode = code
    private fun hidden(c: FbCode): Int = c.code.length
    fun use(): Int = hidden(code)

    class Nested(val c: FbCode) {
        fun get(): FbCode = c
    }
}

open class FbOpen(val c: FbCode) {
    open fun overridable(c: FbCode): Int = 1
    fun closed(c: FbCode): Int = 2
}

abstract class FbAbstract {
    abstract fun abs(c: FbCode): Int
    fun concrete(c: FbCode): Int = abs(c)
}

interface FbInterface {
    fun member(c: FbCode): Int
    fun withBody(c: FbCode): Int = 3
}

sealed class FbSealed(val c: FbCode) {
    class Sub(c: FbCode) : FbSealed(c)
}

data class FbData(val c: FbCode, val n: Int)

class FbCtor(val c: FbCode = FbCode("d"), val n: Int = 1)

private class FbPrivateClass(val c: FbCode) {
    fun get(c: FbCode): Int = 1
}

object FbObject {
    fun obj(c: FbCode): Int = 4

    @JvmStatic
    fun stat(c: FbCode): Int = 5
}

class FbCompanion {
    companion object {
        fun comp(c: FbCode): Int = 6

        @JvmStatic
        fun compStatic(c: FbCode): FbCode = c
    }
}

enum class FbEnum(val c: FbCode) {
    A(FbCode("a"));

    fun get(c: FbCode): Int = 7
}

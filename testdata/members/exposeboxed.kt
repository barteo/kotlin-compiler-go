// @JvmExposeBoxed: the boxed forms Java calls, next to the mangled and
// unboxed declarations.
@file:OptIn(ExperimentalStdlibApi::class)

@JvmInline
value class EbCode(val code: String)

@JvmInline
@JvmExposeBoxed
value class EbId(val id: Int = 7) : Comparable<EbId> {
    init {
        require(id >= 0)
    }

    constructor(s: String) : this(s.length)

    val twice: Int get() = id * 2
    fun plus(other: EbId): EbId = EbId(id + other.id)
    override fun compareTo(other: EbId): Int = id.compareTo(other.id)
}

@JvmExposeBoxed("ebMake")
fun ebCreate(): EbCode = EbCode("c")

@JvmExposeBoxed
fun ebLength(c: EbCode): Int = c.code.length

@JvmExposeBoxed("ebWrapAll")
@JvmOverloads
fun ebWrap(a: String = "a", b: String = "b"): EbCode = EbCode(a + b)

@JvmExposeBoxed
fun EbCode.ebExt(n: Int): EbCode = EbCode(code.repeat(n))

@get:JvmExposeBoxed("ebTopGet")
val ebTop: EbCode get() = EbCode("top")

@JvmExposeBoxed
class EbHolder(val code: EbCode, var id: EbId) {
    constructor(s: String) : this(EbCode(s), EbId(1))

    fun rename(c: EbCode): EbHolder = EbHolder(c, id)
    fun same(): EbCode = code

    @JvmName("renamedSame")
    fun same2(): EbCode = code
    private fun hidden(c: EbCode): Int = c.code.length
    open class Nested
    fun use(): Int = hidden(code)
}

class EbCtor @JvmExposeBoxed constructor(val c: EbCode = EbCode("d"), val n: Int = 1)

class EbOverloads @JvmOverloads @JvmExposeBoxed constructor(val c: EbCode = EbCode("o"), val n: Int = 1)

@JvmExposeBoxed
data class EbData(val c: EbCode, val n: Int)

class EbStatics {
    companion object {
        @JvmExposeBoxed
        @JvmStatic
        fun make(): EbCode = EbCode("m")

        @JvmExposeBoxed
        @JvmStatic
        fun take(c: EbCode): String = c.code

        @JvmStatic
        var current: EbCode = EbCode("cur")
            @JvmExposeBoxed get
            @JvmExposeBoxed set
    }
}

object EbObject {
    @JvmExposeBoxed
    @JvmStatic
    fun make(): EbCode = EbCode("o")

    @JvmStatic
    fun plain(): EbCode = EbCode("p")
}

class EbVersioned(val s: String = "s", @IntroducedAt("2") val code: EbCode = EbCode("v"))

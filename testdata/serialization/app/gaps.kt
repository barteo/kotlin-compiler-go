package app

import kotlinx.serialization.Serializable

// Properties in the class body that an init block or a constructor sets
// are required: the synthetic constructor sets them to what was read, and
// then runs the init blocks, which set them again, as kotlinc's plugin does.
@Serializable
class InitSet(val a: Int) {
    val b: Int
    var c: String
    lateinit var d: String

    init {
        b = a * 2
        c = "c$a"
    }

    override fun toString() = "InitSet($a, $b, $c, ${if (::d.isInitialized) d else "-"})"
}

// Properties with accessors of their own: write$Self reads them with
// their getters, and the synthetic constructor sets their fields.
@Serializable
class Accessors(val a: Int = 1) {
    var clamped: Int = 5
        set(v) {
            field = if (v < 0) 0 else v
        }
    val doubled: Int = 3
        get() = field * 2
    var priv: String = "p"
        private set
    val computed: Int get() = a + 100
    val lazyField: Int
        get() = field + 1

    init {
        lazyField = 7
    }

    override fun toString() = "Accessors($a, $clamped, $doubled, $priv, $computed, $lazyField)"
}

// Classes without a primary constructor: their properties are the body's,
// those that a constructor sets required.
@Serializable
class NoPrimary {
    val x: Int
    var y: String = "y"

    constructor(x: Int) {
        this.x = x
    }

    constructor(x: Int, y: String) {
        this.x = x
        this.y = y
    }

    override fun toString() = "NoPrimary($x, $y)"
}

open class PlainBase {
    val tag = "plain"
}

@Serializable
open class NoPrimarySub : PlainBase {
    var n: Int = 0

    constructor() : super()
    constructor(n: Int) : super() {
        this.n = n
    }

    override fun toString() = "NoPrimarySub($n, $tag)"
}

@Serializable
class NoPrimaryLeaf(val m: Int = 2) : NoPrimarySub(3) {
    override fun toString() = "NoPrimaryLeaf($m, ${super.toString()})"
}

fun gaps() {
    check("initSet", InitSet.serializer(), InitSet(3).apply { d = "dd" })
    println(kotlinx.serialization.json.Json.Default.decodeFromString(InitSet.serializer(), """{"a":1,"b":9,"c":"z","d":"q"}"""))
    fails("initSetMissing", InitSet.serializer(), """{"a":1}""")
    check("accessors", Accessors.serializer(), Accessors(2).also { it.clamped = -4 })
    println(kotlinx.serialization.json.Json.Default.decodeFromString(Accessors.serializer(), """{"doubled":10,"clamped":7,"lazyField":1}"""))
    println(Accessors.serializer().descriptor)
    check("noPrimary", NoPrimary.serializer(), NoPrimary(1))
    check("noPrimary2", NoPrimary.serializer(), NoPrimary(2, "q"))
    fails("noPrimaryMissing", NoPrimary.serializer(), "{}")
    check("noPrimarySub", NoPrimarySub.serializer(), NoPrimarySub(4))
    check("noPrimaryLeaf", NoPrimaryLeaf.serializer(), NoPrimaryLeaf(5))
}

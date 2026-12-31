// The UNNECESSARY_LATEINIT warnings kotlinc 2.5.0 reports of the
// lateinit properties below, as TestWarningsLateinit reads them: each
// line ends with a comment naming the warnings it reports, if any.
class Test {
    lateinit var someRunnable: Runnable // UNNECESSARY_LATEINIT
    init {
        someRunnable = Runnable { someRunnable.run() }
    }
}
class Foo {
    lateinit var bar: String // UNNECESSARY_LATEINIT
    init {
        bar = ""
    }
}
class Foo2 {
    lateinit var bar: String
    init {
        println(bar)
        bar = ""
    }
}
class Foo3 {
    lateinit var bar: String // UNNECESSARY_LATEINIT
    init {
        if (System.currentTimeMillis() > 0) bar = "" else bar = "x"
    }
}
class Foo4(x: Int) {
    lateinit var bar: String // UNNECESSARY_LATEINIT
    init { foo() ; bar = "" }
    fun foo() { println(bar) }
}
class Foo5 {
    lateinit var bar: String // UNNECESSARY_LATEINIT
    init { bar = ""; bar = "" }
}
class Foo6 {
    lateinit var bar: String // UNNECESSARY_LATEINIT
    init { this.bar = "" }
}
class Foo7 {
    @Transient lateinit var bar: String
    init { bar = "" }
}
class Foo8 {
    lateinit var bar: String
    init { run { bar = "" } }
}
class Foo9 {
    lateinit var bar: String // UNNECESSARY_LATEINIT
        private set
    init { bar = "" }
}
object O {
    lateinit var bar: String // UNNECESSARY_LATEINIT
    init { bar = "" }
}
lateinit var top: String
fun c(): Boolean = true
class A1 {
    lateinit var x: String
    init { if (c()) x = "" }
}
class A2 {
    lateinit var x: String
    init { try { x = "" } catch (e: Exception) { } }
}
class A3 {
    lateinit var x: String // UNNECESSARY_LATEINIT
    init { try { x = "" } finally { } }
}
class A4 {
    lateinit var x: String
    init { while (c()) { x = "" } }
}
class A5 {
    lateinit var x: String
    init { println(this.x); x = "" }
}
class A6 {
    lateinit var x: String
    init { x = x + "" }
}
class A7 {
    lateinit var x: String
    val y = x.length
    init { x = "" }
}
class A8 {
    lateinit var x: String // UNNECESSARY_LATEINIT
    init { x = ""; println(x) }
}
class A9 {
    lateinit var x: String // UNNECESSARY_LATEINIT
    init { do { x = "" } while (c()) }
}
class A10 {
    lateinit var x: String // UNNECESSARY_LATEINIT
    init { when { c() -> x = "a"; else -> x = "b" } }
}
class A11 {
    lateinit var x: String // UNNECESSARY_LATEINIT
    init { if (!c()) throw Exception(); x = "" }
}
class A13 {
    lateinit var x: String // UNNECESSARY_LATEINIT
    init { x = ""; ::x.isInitialized } // RETURN_VALUE_NOT_USED
}
class A14(val p: String) {
    lateinit var x: String // UNNECESSARY_LATEINIT
    init { x = p }
    constructor() : this("")
}
class A15 {
    lateinit var x: String // UNNECESSARY_LATEINIT
    val y: String
    init { y = ""; x = y }
}
open class B { open fun f() {} }
class A16 : B() {
    lateinit var x: String // UNNECESSARY_LATEINIT
    init { f(); x = "" }
}
class A17 {
    private lateinit var x: String // UNNECESSARY_LATEINIT
    init { x = "" }
}
class A18 {
    lateinit var x: String // UNNECESSARY_LATEINIT
    init { x = "" }
    fun reset() { x = "q" }
}
class A19 {
    lateinit var x: String
    init { listOf(1).forEach { x = "" } }
}
class Cyc1 {
    lateinit var bar: String
    constructor() { bar = "" }
    constructor(a: Int) : this(a) { } // error
}
class Cyc2 {
    lateinit var bar: String // UNNECESSARY_LATEINIT
    constructor() { bar = "" }
    constructor(a: Int) : this(a, "") { bar = "" } // error
    constructor(a: Int, b: String) : this(a) { bar = "" } // error
}
class Cyc3 {
    lateinit var bar: String // UNNECESSARY_LATEINIT
    constructor() { bar = "" }
    constructor(a: Int) : this(a) { bar = "" } // error
}
class Cyc4 {
    lateinit var bar: String
    constructor() { }
    constructor(a: Int) : this(a) { bar = "" } // error
}

// Code that may run after the constructor, a lambda not inlined, a local
// function or a member of an object or a local class, doesn't count: what
// it reads or assigns. An object's initializers and a lambda inlined or
// run in place do. A lambda whose receiver is of the class assigns and
// reads the receiver's property, which doesn't count, but for this@C.x.
fun takesLater(f: () -> Unit) {}
inline fun takesInline(f: () -> Unit) {}
class L1 {
    lateinit var a: String // UNNECESSARY_LATEINIT
    lateinit var b: String // UNNECESSARY_LATEINIT
    init {
        a = ""
        val o = object { fun f() = b }
        b = ""
    }
}
class L2 {
    lateinit var a: String // UNNECESSARY_LATEINIT
    init {
        class L { val x = a }
        L()
        a = ""
    }
}
class L3 {
    lateinit var a: String // UNNECESSARY_LATEINIT
    val o = object { fun f() = a }
    init { a = "" }
}
class L4 {
    lateinit var a: String
    val o = object { val x = a }
    init { a = "" }
}
class L5 {
    lateinit var a: String
    init {
        val o = object { val x = run { a } }
        a = ""
    }
}
class L6 {
    lateinit var a: String // UNNECESSARY_LATEINIT
    init {
        val o = object { fun f() { run { println(a) } } }
        a = ""
    }
}
class L7 {
    lateinit var a: String // UNNECESSARY_LATEINIT
    init {
        val g = { listOf(1).forEach { println(a) } }
        a = ""
    }
}
class L8 {
    lateinit var a: String // UNNECESSARY_LATEINIT
    init {
        takesLater { println(a) }
        a = ""
    }
}
class L9 {
    lateinit var a: String
    init {
        takesInline { println(a) }
        a = ""
    }
}
class L10 {
    lateinit var a: String // UNNECESSARY_LATEINIT
    init {
        a = ""
        takesLater { a = "y" }
        takesInline { a = "y" }
        fun h() { a = "z" }
        val o = object { fun f() { a = "" } }
        class L { init { a = "" } }
    }
}
class L11 {
    lateinit var a: String // UNNECESSARY_LATEINIT
    init { with(1) { a = "" } }
}
class L12 {
    lateinit var a: String
    init { run { a = "" } }
}
class L13 {
    lateinit var a: String // UNNECESSARY_LATEINIT
    init { kotlin.run { a = "" } }
}
class L14 {
    lateinit var a: String
    init { with(this) { a = "" } }
}
class L15 {
    lateinit var a: String // UNNECESSARY_LATEINIT
    init { with(this) { this@L15.a = "" } }
}
class L16 {
    lateinit var a: String // UNNECESSARY_LATEINIT
    init {
        run { println(a) }
        a = ""
    }
}
class L17 {
    lateinit var a: String
    init {
        1.let { println(a) }
        a = ""
    }
}
class L18<T : Any>(t: T) {
    lateinit var a: T // UNNECESSARY_LATEINIT
    init { a = t }
}
class L19<T : CharSequence>(t: T) {
    lateinit var a: T // UNNECESSARY_LATEINIT
    init { a = t }
}
class L20<T>(t: T & Any) {
    lateinit var a: T & Any // UNNECESSARY_LATEINIT
    init { a = t }
}

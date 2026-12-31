// The warnings kotlinc 2.5.0 reports of x.f() that may invoke a property
// f whose type is omitted, as TestWarningsOrderDependent reads them: the
// property is being inferred, or its inference runs into a cycle, so the
// result depends on the order of inference (KT-76240). Its own
// initializer, val d = O1.d(), is a loop of one, which isn't reported.
fun Int.f(): String = "ext func"
fun String.g(): Boolean = false
fun Int.h(): String = ""

class Foo {
    val f = f()
    fun f() = 42.f() // IMPLICIT_PROPERTY_TYPE_MAKES_BEHAVIOR_ORDER_DEPENDANT
}

class Bar {
    fun g() = "s2".g() // IMPLICIT_PROPERTY_TYPE_MAKES_BEHAVIOR_ORDER_DEPENDANT
    val g = g() // error
}

class Loop(val b1: Boolean, val b2: Boolean) {
    fun k() = h()
    fun h() = if (b1) 42.h() else true // IMPLICIT_PROPERTY_TYPE_MAKES_BEHAVIOR_ORDER_DEPENDANT
    val h = if (b2) h() else false // error
}

object O1 {
    fun d(): Any = Any()
}

object O2 {
    val d = O1.d()
}

class Typed {
    val f5: Int.() -> Unit = {}
    val g5 = f5
    val x = 42.g5()
}

fun Int.g5(): String = ""

// A delegated property is inferred through its delegate: not from it,
// val q by lazy { "a".q() }, but from elsewhere.
fun Int.dl(): String = ""
fun String.dq(): Int = 1
class Del<T>(val v: T) { operator fun getValue(t: Any?, p: kotlin.reflect.KProperty<*>): T = v }

class Lazy1 {
    val dl by lazy { dl() }
    fun dl() = 42.dl() // IMPLICIT_PROPERTY_TYPE_MAKES_BEHAVIOR_ORDER_DEPENDANT
}

class Lazy2 {
    val dl by Del(dl())
    fun dl() = 42.dl() // IMPLICIT_PROPERTY_TYPE_MAKES_BEHAVIOR_ORDER_DEPENDANT
}

class Lazy3 {
    val dl: String by lazy { dl() }
    fun dl() = 42.dl()
}

class Lazy4 {
    val dq by lazy { "a".dq() }
}

// A member extension of the class that x.f() may call is taken before
// the property's invoke.
class MemberExt {
    val me = me()
    fun me() = "z".me()
    private fun String.me(): Int = 2
}

open class MemberExtBase { fun String.mu(): Int = 2 }
class MemberExtSub : MemberExtBase() {
    val mu = mu()
    fun mu() = "z".mu()
}

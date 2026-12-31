// Properties delegated to final properties, objects, this and constants,
// which kotlinc compiles without delegates' fields (see
// testdata/members/rereadDelegates.kt): the delegate is evaluated once
// where the property is initialized, and again by each accessor, and
// kotlin-reflect's getDelegate gets it from getX$delegate.
import kotlin.reflect.KProperty
import kotlin.reflect.jvm.isAccessible

class Impl(val name: String) {
    var gets = 0
    var last = ""
    operator fun getValue(t: Any?, p: KProperty<*>): String {
        gets++
        return "$name.${p.name}#$gets"
    }
    operator fun setValue(t: Any?, p: KProperty<*>, v: String) {
        last = "$name.${p.name}=$v"
    }
}

operator fun Int.getValue(t: Any?, p: KProperty<*>) = "int $this ${p.name}"

object Tag {
    init { println("Tag init") }
    operator fun getValue(t: Any?, p: KProperty<*>) = "tag ${p.name}"
}

val top = Impl("top")
val topS by top
var topM by top

class A(val impl: Impl) {
    val s by impl
    var m by impl
    private val p by impl
    fun readP() = p
}

class Lit { val one by 1 }
class ByObj { val t by Tag }

class Outer(val impl: Impl) {
    inner class In { val s by impl }
}

class Local(val impl: Impl) {
    // The outer class's this is captured: the delegate is kept.
    fun f(): String {
        class L { val s by impl }
        val l = L()
        return l.s + " " + L::class.java.declaredFields.any { it.name == "s\$delegate" }
    }
}

class Ext(val impl: Impl) {
    val Int.twice by impl
    fun use(n: Int) = n.twice
}

object Holder {
    val impl = Impl("holder")
    val s by impl
}

class Comp {
    companion object {
        val impl = Impl("comp")
        val s by impl
    }
}

fun main() {
    println(topS)
    topM = "v"
    println(topM + " " + top.last)

    val a = A(Impl("a"))
    println(a.s)
    a.m = "w"
    println(a.m + " " + a.impl.last)
    println(a.readP())

    println(Lit().one)
    println("before ByObj")
    println(ByObj().t)

    val o = Outer(Impl("outer"))
    println(o.In().s)
    println(Local(Impl("local")).f())
    println(Ext(Impl("ext")).use(2))
    println(Holder.s)
    println(Comp.s)

    // The delegates, through getX$delegate.
    val sRef = A::s
    sRef.isAccessible = true
    println(sRef.getDelegate(a) === a.impl)
    val topRef = ::topS
    topRef.isAccessible = true
    println(topRef.getDelegate() === top)
    val oneRef = Lit::one
    oneRef.isAccessible = true
    println(oneRef.getDelegate(Lit()))
    val tRef = ByObj::t
    tRef.isAccessible = true
    println(tRef.getDelegate(ByObj()) === Tag)
    val hRef = Holder::s
    hRef.isAccessible = true
    println(hRef.getDelegate() === Holder.impl)
    val cRef = Comp.Companion::s
    cRef.isAccessible = true
    println(cRef.getDelegate() === Comp.impl)
    println(A::class.java.declaredFields.map { it.name }.sorted())
    println(Holder::class.java.declaredFields.map { it.name }.sorted())
}

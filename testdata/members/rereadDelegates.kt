// A property delegated to what its accessors can evaluate again with the
// same value, a final property with the default getter (of this, of an
// object, top-level or of an outer class, read through such properties),
// an object, this or a constant, has no delegate's field, as kotlinc
// compiles it: its accessors evaluate the delegate again, and a private
// static getX$delegate returns it for reflection. A lateinit or var
// property, an open one or a call keeps the field.
package rereaddelegates

import kotlin.reflect.KProperty

class Impl {
    operator fun getValue(t: Any?, p: KProperty<*>) = "x"
    operator fun setValue(t: Any?, p: KProperty<*>, v: String) {}
}

operator fun Int.getValue(t: Any?, p: KProperty<*>) = "i$this"

object Obj { operator fun getValue(t: Any?, p: KProperty<*>) = "o" }

val top = Impl()
val topS by top
var topM by top
val Int.topExt by top

class A(val impl: Impl) { val s by impl; var m by impl }
object Holder { val d = Impl() }
class B { val s by Holder.d }
class C { val s by top }
class D(private val impl: Impl) { val s by impl }
class Priv(val impl: Impl) { private val s by impl; fun r() = s }
class Self { operator fun getValue(t: Any?, p: KProperty<*>) = "s"; val s by this }
class Lit { val s by 1 }
class ObjD { val s by Obj }
class Ext(val impl: Impl) { val Int.s by impl }
object InObj { val impl = Impl(); val s by impl }
object InObj2 { val n = Holder2(); val s by n.impl }
object JvmSt { @JvmStatic val s by top }
class Comp { companion object { val impl = Impl(); val s by impl } }
class Gen<T>(val impl: Impl, val t: T) { val s by impl }
class Ann(val impl: Impl) { @delegate:Transient val s by impl }
class Outer(val impl: Impl) { inner class In { val s by impl } }
class Holder2 { val impl = Impl() }
class Nested { val n = Holder2(); val s by n.impl }
open class OpenH { val impl = Impl() }
class Q(val h: OpenH) { val s by h.impl }
class J(@JvmField val impl: Impl) { val s by impl }
class IR(val h: Holder2) { inner class In { val s by h::impl } }
class InitObj(val impl: Impl) { val h = object { val s by impl } }
class LocalOwn { fun f(): String { class L(val own: Impl) { val s by own }; return L(Impl()).s } }

// These keep the field (and so does one in a class declared in a
// function that reads the outer class's property, whose this is a
// captured value there: see testdata/run/stdlibReflectRereadDelegates.kt).
open class E(open val impl: Impl) { val s by impl }
class F { var impl = Impl(); val s by impl }
class G2 { val impl get() = Impl(); val s by impl }
class Lt { lateinit var impl: Impl; val s by impl }
class Call { val s by Impl() }

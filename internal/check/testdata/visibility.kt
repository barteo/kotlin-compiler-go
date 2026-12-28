// REDUNDANT_VISIBILITY_MODIFIER, with -Wextra: a visibility modifier that
// gives a declaration the visibility it has without one, or that the
// private or local class it is in hides.
fun f(): Any {
    class LocalClass {
        internal var foo = 0 // REDUNDANT_VISIBILITY_MODIFIER
        public fun bar() {} // REDUNDANT_VISIBILITY_MODIFIER
        private fun baz() {}
    }
    LocalClass().foo = 1
    return object {
        internal fun x() {} // REDUNDANT_VISIBILITY_MODIFIER
    }
}
public class C(public val a: Int, internal val b: Int) { // REDUNDANT_VISIBILITY_MODIFIER
    public val foo: Int = 0 // REDUNDANT_VISIBILITY_MODIFIER
    public fun bar() {} // REDUNDANT_VISIBILITY_MODIFIER
    internal fun baz() {}
    public class N // REDUNDANT_VISIBILITY_MODIFIER
    public interface NI // REDUNDANT_VISIBILITY_MODIFIER
    public object O // REDUNDANT_VISIBILITY_MODIFIER
    public companion object // REDUNDANT_VISIBILITY_MODIFIER
}
private class P {
    internal fun f() {} // REDUNDANT_VISIBILITY_MODIFIER
    public fun g() {} // REDUNDANT_VISIBILITY_MODIFIER
    internal class Q { // REDUNDANT_VISIBILITY_MODIFIER
        internal fun h() {} // REDUNDANT_VISIBILITY_MODIFIER
    }
    protected fun pr() {}
}
internal class I {
    public fun f() {} // REDUNDANT_VISIBILITY_MODIFIER
    internal fun g() {}
}
open class D {
    protected open fun a() {}
    protected open fun b() {}
    public open fun c() {} // REDUNDANT_VISIBILITY_MODIFIER
    internal open fun d() {}
}
class E : D() {
    protected override fun a() {} // REDUNDANT_VISIBILITY_MODIFIER
    public override fun b() {}
    public override fun c() {} // REDUNDANT_VISIBILITY_MODIFIER
    internal override fun d() {} // REDUNDANT_VISIBILITY_MODIFIER
}
enum class F private constructor(val x: Int) { A(1) } // REDUNDANT_VISIBILITY_MODIFIER
sealed class G protected constructor() { // REDUNDANT_VISIBILITY_MODIFIER
    protected constructor(x: Int) : this() // REDUNDANT_VISIBILITY_MODIFIER
    private constructor(x: Double) : this()
}
class H public constructor() // REDUNDANT_VISIBILITY_MODIFIER
interface II {
    public fun i() // REDUNDANT_VISIBILITY_MODIFIER
    private fun j() {}
}
public typealias TA = Int // REDUNDANT_VISIBILITY_MODIFIER
public var top = 0 // REDUNDANT_VISIBILITY_MODIFIER
    public get // REDUNDANT_VISIBILITY_MODIFIER
    private set
var top2 = 0
    public set // REDUNDANT_VISIBILITY_MODIFIER
open class J {
    protected var x = 0
        protected set // REDUNDANT_VISIBILITY_MODIFIER
    protected val y = 0
        protected get // REDUNDANT_VISIBILITY_MODIFIER
}
open class Owner {
    open class Base {
        protected open fun foo() {}
        internal open fun bar() {}
    }
    protected class ProtectedDerived : Base() {
        public override fun foo() {}
        public override fun bar() {}
    }
    internal class InternalDerived : Base() {
        public override fun foo() {}
        public override fun bar() {} // REDUNDANT_VISIBILITY_MODIFIER
    }
    private class PrivateDerived : Base() {
        public override fun foo() {}
        public override fun bar() {} // REDUNDANT_VISIBILITY_MODIFIER
    }
}
@Suppress("REDUNDANT_VISIBILITY_MODIFIER") public fun suppressed() {}

// Override properties: without a modifier, they have the visibility of
// the properties they override, and a var's modifier is its setter's too.
abstract class PA {
    open var attribute = "a"
        protected set
    protected open val pv = 1
    internal open val iv = 1
}

class PC1 : PA() {
    public override var attribute = super.attribute // REDUNDANT_VISIBILITY_MODIFIER
        public set
    protected override val pv = 2 // REDUNDANT_VISIBILITY_MODIFIER
    public override val iv = 3
}

abstract class PB2 : PA() {
    override var attribute = "b"
        public set
    override val pv = 4
}

class PC2 : PB2() {
    public override var attribute = super.attribute // REDUNDANT_VISIBILITY_MODIFIER
    protected override val pv = 5 // REDUNDANT_VISIBILITY_MODIFIER
}

class PC3 : PA() {
    public override var attribute = super.attribute
}

abstract class PB4 : PA() {
    override var attribute = "b"
}

class PC4 : PB4() {
    public override var attribute = super.attribute
}

interface PI { val x: Int }
class PD2 : PI { public override val x = 1 } // REDUNDANT_VISIBILITY_MODIFIER
annotation class AnnoI(val i: Int)
@AnnoI(i = object { // error
    fun foo() = 1
    private fun bar() = 2
    public val baz = 3 // REDUNDANT_VISIBILITY_MODIFIER
}.foo())
class InAnnotationArgument
class NamesObject : Object() { // PLATFORM_CLASS_MAPPED_TO_KOTLIN
    protected override fun clone(): Any = this
    public override fun toString(): String = "" // REDUNDANT_VISIBILITY_MODIFIER
    fun f() = notifyAll()
}
class ProtectedJava : java.util.AbstractList<String>() {
    override val size: Int get() = 0
    override fun get(index: Int): String = ""
    protected override fun removeRange(fromIndex: Int, toIndex: Int) {}
}

// An override's accessors: its getter has its visibility, its setter
// that of the setters it overrides.
abstract class AccBase {
    open var w: Int = 0
        protected set
    protected open var x: Int = 0
    open val y: Int get() = 1
    open var z: Int = 0
    internal open var q: Int = 0
    open val v: Int get() = 1
    protected open val pv: Int get() = 1
    open var r: Int = 0
        internal set
}
class Acc1 : AccBase() {
    override var w: Int = 0
        public set
    override var x: Int = 0
        protected set // REDUNDANT_VISIBILITY_MODIFIER
    override val y: Int public get() = 2 // REDUNDANT_VISIBILITY_MODIFIER
    override var z: Int = 0
        public set // REDUNDANT_VISIBILITY_MODIFIER
    override var v: Int = 0
        public set // REDUNDANT_VISIBILITY_MODIFIER
}
class Acc2 : AccBase() {
    override var w: Int = 0
        protected set // REDUNDANT_VISIBILITY_MODIFIER
    public override var q: Int = 0
        internal set // REDUNDANT_VISIBILITY_MODIFIER
    public override var pv: Int = 0
        protected set // REDUNDANT_VISIBILITY_MODIFIER
}
abstract class AccMiddle : AccBase() {
    abstract override var q: Int
}
class Acc3 : AccMiddle() {
    override var q: Int = 0
        internal set // REDUNDANT_VISIBILITY_MODIFIER
}
class AccOuter {
    private class Hidden : AccBase() {
        override var r: Int = 0
            public set // REDUNDANT_VISIBILITY_MODIFIER
    }
}

// An override without a modifier has the visibility of the members it
// overrides, in turn.
abstract class Chain0 {
    protected open fun f() {}
    internal open fun g() {}
    open fun h() {}
    protected open val p: Int get() = 1
    open var w: Int = 0
        protected set
}
open class Chain1 : Chain0() {
    override fun f() {}
    override fun g() {}
    override fun h() {}
    override val p: Int get() = 2
    override var w: Int = 0
}
class Chain2 : Chain1() {
    protected override fun f() {} // REDUNDANT_VISIBILITY_MODIFIER
    internal override fun g() {} // REDUNDANT_VISIBILITY_MODIFIER
    public override fun h() {} // REDUNDANT_VISIBILITY_MODIFIER
    protected override val p: Int get() = 3 // REDUNDANT_VISIBILITY_MODIFIER
    override var w: Int = 0
        protected set // REDUNDANT_VISIBILITY_MODIFIER
}
open class Chain3 : Chain1()
class Chain4 : Chain3() {
    protected override fun f() {} // REDUNDANT_VISIBILITY_MODIFIER
    public override var w: Int = 0
}
interface ChainI { fun i(); var q: Int }
abstract class ChainJ : ChainI { abstract override fun i() }
open class ChainK : ChainJ() { public override fun i() {}; override var q: Int = 0 } // REDUNDANT_VISIBILITY_MODIFIER
class ChainL : ChainK() { public override var q: Int = 0 } // REDUNDANT_VISIBILITY_MODIFIER
open class ChainM : Chain0() {
    override var w: Int = 0
        public set
}
class ChainN : ChainM() { public override var w: Int = 0 } // REDUNDANT_VISIBILITY_MODIFIER

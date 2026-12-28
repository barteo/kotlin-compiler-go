package sc

// Calls of members that override built-in members whose JVM methods have
// other names (size(), length(), charAt(int), keySet(), remove(int),
// intValue() and the others), and of members delegated to $$delegate_N
// fields, which TestSpecialCalls compiles with kotlinc and kc and
// compares: kotlinc calls the Java names, and a delegate's own class.

class Cs(val s: String) : CharSequence {
    override val length: Int get() = s.length
    override fun get(index: Int): Char = s[index]
    override fun subSequence(startIndex: Int, endIndex: Int): CharSequence = s.subSequence(startIndex, endIndex)
}
class L : AbstractList<Int>() {
    override val size: Int get() = 3
    override fun get(index: Int) = index
}
abstract class L3 : AbstractList<Int>()
class ML : AbstractMutableList<String>() {
    override val size get() = 0
    override fun get(index: Int) = ""
    override fun add(index: Int, element: String) {}
    override fun removeAt(index: Int) = ""
    override fun set(index: Int, element: String) = ""
}
class Mp : AbstractMap<String, Int>() {
    override val entries: Set<Map.Entry<String, Int>> get() = emptySet()
}
class N : Number() {
    override fun toByte(): Byte = 1
    override fun toDouble() = 1.0
    override fun toFloat() = 1f
    override fun toInt() = 1
    override fun toLong() = 1L
    override fun toShort(): Short = 1
}
interface MyCs : CharSequence
abstract class JL : java.util.AbstractList<String>() {
    override val size get() = 2
}

fun sizes(l: L, l3: L3, ml: ML, mp: Mp, jl: JL) = "" + l.size + l3.size + ml.size + mp.size + jl.size + l[0]
fun maps(mp: Mp) = "" + mp.keys + mp.values + mp.entries
fun removes(ml: ML) = ml.removeAt(0).length
fun chars(c: Cs, my: MyCs) = "" + c.length + c[0] + my.length + my[0]
fun numbers(n: N) = n.toInt() + n.toLong() + n.toDouble() + n.toFloat()

interface I { fun f(): Int }
open class Impl : I { override fun f() = 2 }
class Sub : Impl()
private class Priv : I { override fun f() = 3 }
fun mk(): Impl = Impl()
class A(b: Impl) : I by b
class B : I by object : I { override fun f() = 4 }
class C : I by Priv()
class D : I by mk()
class E<T : I>(t: T) : I by t
class F(s: Sub) : I by s
class K : Runnable by Thread()
class Cd(c: Cs) : CharSequence by c
class Ld(l: L) : List<Int> by l

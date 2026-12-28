// Calls that kc makes by other names or through other classes than the
// source says: the Java names of built-in members (size(), length()),
// the delegate's own class for class delegation, and the inlined init
// function of Array(n, x::f), whose receiver is evaluated once.

// A class that implements Collection, or CharSequence, with a member it
// inherits from a class that doesn't: called by its Kotlin name.
open class Sized<T> {
    open val size: Int = 56
}

class SizedCollection : Sized<String>(), Collection<String> {
    override fun contains(element: String) = false
    override fun containsAll(elements: Collection<String>) = false
    override fun isEmpty() = false
    override fun iterator(): Iterator<String> = emptyList<String>().iterator()
}

open class Lengthy {
    val length: Int get() = 3
    open fun get(index: Int): Char = 'p'
}

class LengthySequence : Lengthy(), CharSequence {
    override fun subSequence(startIndex: Int, endIndex: Int): CharSequence = ""
}

// A size that also overrides a generic interface's, whose getter returns
// an Integer: size() returns an int.
interface Boxed<T> {
    @Suppress("UNCHECKED_CAST")
    val size: T get() = 56 as T
}

class BoxedSize : Collection<String>, Boxed<Int> {
    override fun isEmpty() = false
    override fun contains(element: String) = false
    override fun iterator(): Iterator<String> = emptyList<String>().iterator()
    override fun containsAll(elements: Collection<String>) = false
    override val size: Int get() = super.size
}

// Delegation to a class whose override takes a value class where the
// interface takes a type parameter.
@JvmInline
value class Z(val x: Int)

interface Gen<T> {
    fun combine(a: T, z: Z): T
    fun make(): T
}

class ZGen : Gen<Z> {
    override fun combine(a: Z, z: Z) = Z(a.x + z.x)
    override fun make() = Z(3)
}

class ByZGen : Gen<Z> by ZGen()

class Holder(val s: String) {
    fun at(i: Int) = s[i]
    fun times(i: Int) = i * 10
}

var evaluated = 0

fun holder(): Holder {
    evaluated++
    return Holder("xyz")
}

fun main() {
    val sc = SizedCollection()
    println(sc.size)
    println((sc as Sized<String>).size)
    println((sc as Collection<String>).size)
    val ls = LengthySequence()
    println(ls.length)
    println(ls.get(1))
    println((ls as Lengthy).length)
    val bs = BoxedSize()
    println(bs.size)
    println((bs as Boxed<Int>).size)

    val g = ByZGen()
    println(g.combine(Z(1), Z(2)))
    println(g.make())
    val gen: Gen<Z> = g
    println(gen.combine(Z(4), Z(5)))

    println(Array(3, holder()::at).joinToString())
    println(IntArray(3, holder()::times).joinToString())
    println(Array(2, "ab"::get).joinToString())
    println(evaluated)
}

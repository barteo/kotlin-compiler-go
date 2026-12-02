import java.lang.invoke.MethodHandle
import java.lang.invoke.MethodHandles
import java.lang.invoke.MethodType
import java.lang.invoke.WrongMethodTypeException

class Counter(@JvmField var n: Int) {
    fun add(k: Int): Int {
        n += k
        return n
    }
    fun scaled(k: Long, f: Double): Double = n * k * f
    override fun toString() = "Counter($n)"
}

@JvmInline
value class Meters(val m: Int)

object Funcs {
    @JvmStatic fun twice(s: String, n: Int): String = s.repeat(n)
    @JvmStatic fun hello() = println("hello")
    @JvmStatic fun all(b: Byte, s: Short, c: Char, z: Boolean, f: Float, j: Long): String = "$b $s $c $z $f $j"
    @JvmStatic fun maybe(x: Int?): Int? = x?.plus(1)
    @JvmStatic fun describe(a: Any?): String = "described $a"
    @JvmStatic fun nothing(v: Void?): String = "got $v"
}

fun attempt(what: String, f: () -> Any?) {
    try {
        println("$what: ${f()}")
    } catch (e: WrongMethodTypeException) {
        println("$what: WrongMethodTypeException")
    }
}

fun main() {
    val l = MethodHandles.lookup()
    val i = Int::class.javaPrimitiveType!!
    val str = String::class.java
    val obj = Any::class.java
    val f = Funcs::class.java

    // invokeExact: the call site's types are the handle's.
    val twice = l.findStatic(f, "twice", MethodType.methodType(str, str, i))
    println(twice.invokeExact("ab", 3) as String)
    val n = 2
    println((twice.invokeExact("xy", n) as String).length)
    val s: String? = twice.invokeExact("q", 1) as? String
    println(s)

    // A void target, called as a statement and as the last statement of a lambda.
    val hello = l.findStatic(f, "hello", MethodType.methodType(Void.TYPE))
    hello.invokeExact()
    listOf(1, 2).forEach { _ -> hello.invokeExact() }
    hello.invokeExact() as Unit

    // Every primitive type.
    val all = l.findStatic(f, "all", MethodType.methodType(str, Byte::class.javaPrimitiveType, Short::class.javaPrimitiveType,
        Char::class.javaPrimitiveType, Boolean::class.javaPrimitiveType, Float::class.javaPrimitiveType, Long::class.javaPrimitiveType))
    println(all.invokeExact(1.toByte(), 2.toShort(), 'c', true, 1.5f, 7L) as String)

    // Boxes, nulls and Any.
    val maybe = l.findStatic(f, "maybe", MethodType.methodType(Int::class.javaObjectType, Int::class.javaObjectType))
    val boxed: Int? = 41
    println(maybe.invokeExact(boxed) as Int?)
    val none: Int? = null
    println(maybe.invokeExact(none) as Int?)
    val describe = l.findStatic(f, "describe", MethodType.methodType(str, obj))
    val any: Any = "thing"
    println(describe.invokeExact(any) as String)
    val nothing = l.findStatic(f, "nothing", MethodType.methodType(str, Void::class.java))
    println(nothing.invokeExact(null) as String)

    // Instance methods, fields and constructors.
    val add = l.findVirtual(Counter::class.java, "add", MethodType.methodType(i, i))
    val c = Counter(10)
    println(add.invokeExact(c, 5) as Int)
    add.invoke(c, 1) // invoke drops the result
    println(c)
    val scaled = l.findVirtual(Counter::class.java, "scaled", MethodType.methodType(Double::class.javaPrimitiveType, Long::class.javaPrimitiveType, Double::class.javaPrimitiveType))
    println(scaled.invokeExact(c, 2L, 0.5) as Double)
    val getN = l.findGetter(Counter::class.java, "n", i)
    val setN = l.findSetter(Counter::class.java, "n", i)
    setN.invokeExact(c, 99)
    println(getN.invokeExact(c) as Int)
    val ctor = l.findConstructor(Counter::class.java, MethodType.methodType(Void.TYPE, i))
    println(ctor.invokeExact(3) as Counter)
    val bound = add.bindTo(c)
    println(bound.invokeExact(1) as Int)

    // A safe call.
    val maybeHandle: MethodHandle? = twice
    println(maybeHandle?.invokeExact("s", 2) as String?)
    val noHandle: MethodHandle? = null
    println(noHandle?.invokeExact("s", 2) as String?)

    // A value class is passed boxed.
    val describeMeters = describe.asType(MethodType.methodType(str, Meters::class.java))
    println(describeMeters.invokeExact(Meters(5)) as String)

    // invoke adapts the call site's types to the handle's.
    println(twice.invoke("z", 2))
    println(twice.invoke("z" as Any, 3 as Any?))
    println(add.invoke(c, 1) as Long)
    val r: Any? = twice.invoke("w", 1)
    println(r)

    // invokeExact doesn't.
    attempt("result as Any") { twice.invokeExact("ab", 3) }
    attempt("argument as Any") { twice.invokeExact("ab" as Any, 3) as String }
    attempt("boxed argument") { twice.invokeExact("ab", 3 as Int?) as String }
    attempt("missing argument") { twice.invokeExact("ab") as String }
    attempt("void as Int") { hello.invokeExact() as Int }
}

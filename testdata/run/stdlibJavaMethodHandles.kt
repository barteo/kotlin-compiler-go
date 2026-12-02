import java.lang.invoke.MethodHandles
import java.lang.invoke.MethodType
import java.lang.invoke.WrongMethodTypeException

open class Point(@JvmField var x: Int, val y: Int) {
    private var secret = "s"
    fun sum(): Int = x + y
    fun scaled(k: Long): Long = (x + y) * k
    open fun name(): String = "Point"
    private fun hidden(): String = "hidden"
    override fun toString() = "Point($x, $y)"
    fun lookupHere(): MethodHandles.Lookup = MethodHandles.lookup()

    companion object {
        @JvmStatic fun origin(): Point = Point(0, 0)
        @JvmField var count = 3
    }
}

class Point3(x: Int, y: Int) : Point(x, y) {
    override fun name(): String = "Point3"
}

fun attempt(what: String, withMessage: Boolean = true, f: () -> Any?) {
    try {
        println("$what: ${f()}")
    } catch (e: Throwable) {
        println("$what: ${e.javaClass.name}" + if (withMessage) ": ${e.message}" else "")
    }
}

fun main() {
    val i = Int::class.javaPrimitiveType!!
    val j = Long::class.javaPrimitiveType!!
    val v = Void.TYPE
    val str = String::class.java

    // MethodType.
    val t1 = MethodType.methodType(i, i, j)
    println(t1)
    println(t1.toMethodDescriptorString())
    println(t1.wrap())
    println(t1.wrap().unwrap() == t1)
    println(t1.parameterCount())
    println(t1.parameterList())
    println(t1.returnType())
    println(t1.changeReturnType(v))
    println(t1.appendParameterTypes(str))
    println(t1.insertParameterTypes(0, str, str))
    println(t1.dropParameterTypes(0, 1))
    println(t1.erase())
    println(t1.generic())
    println(MethodType.genericMethodType(2))
    println(t1.hasPrimitives())
    println(t1.wrap().hasWrappers())
    println(MethodType.methodType(str, listOf(i, str)))
    println(t1 == MethodType.methodType(i, i, j))
    println(t1.hashCode() == MethodType.methodType(i, i, j).hashCode())
    attempt("void param") { MethodType.methodType(i, v) }

    val lookup = MethodHandles.lookup()
    println(MethodHandles.publicLookup())

    // find*.
    val max = lookup.findStatic(Math::class.java, "max", MethodType.methodType(i, i, i))
    println(max)
    println(max.type())
    println(max.invokeWithArguments(3, 9))
    println(max.invokeWithArguments(listOf(10, 2)))

    val sum = lookup.findVirtual(Point::class.java, "sum", MethodType.methodType(i))
    println(sum)
    println(sum.invokeWithArguments(Point(1, 2)))
    val name = lookup.findVirtual(Point::class.java, "name", MethodType.methodType(str))
    println(name.invokeWithArguments(Point3(1, 2)))
    val scaled = lookup.findVirtual(Point::class.java, "scaled", MethodType.methodType(j, j))
    println(scaled.invokeWithArguments(Point(2, 3), 4L))
    println(scaled.invokeWithArguments(Point(2, 3), 4))

    val ctor = lookup.findConstructor(Point::class.java, MethodType.methodType(v, i, i))
    println(ctor)
    println(ctor.invokeWithArguments(5, 6))

    val getX = lookup.findGetter(Point::class.java, "x", i)
    val setX = lookup.findSetter(Point::class.java, "x", i)
    val p = Point(1, 1)
    setX.invokeWithArguments(p, 42)
    println(getX.invokeWithArguments(p))
    println(getX)
    println(setX)

    val count = lookup.findStaticGetter(Point::class.java, "count", i)
    val setCount = lookup.findStaticSetter(Point::class.java, "count", i)
    setCount.invokeWithArguments(7)
    println(count.invokeWithArguments())
    println(count.type())

    val concat = lookup.findVirtual(str, "concat", MethodType.methodType(str, str))
    val hello = concat.bindTo("hello, ")
    println(hello)
    println(hello.invokeWithArguments("world"))
    println(MethodHandles.insertArguments(concat, 1, "!").invokeWithArguments("wow"))
    println(MethodHandles.constant(str, "c").invokeWithArguments())
    println(MethodHandles.identity(i).invokeWithArguments(5))

    // asType.
    val boxedMax = max.asType(MethodType.methodType(Any::class.java, Int::class.javaObjectType, Int::class.javaObjectType))
    println(boxedMax)
    println(boxedMax.invokeWithArguments(4, 8))
    val longMax = max.asType(MethodType.methodType(j, i, i))
    println(longMax.invokeWithArguments(1, 2))
    attempt("asType bad") { max.asType(MethodType.methodType(i, str, i)) }
    attempt("null unbox", false) { boxedMax.invokeWithArguments(null, 1) }
    attempt("wrong box", false) { max.invokeWithArguments("a", 1) }
    attempt("arity") { max.invokeWithArguments(1) }

    // unreflect*.
    val m = Point::class.java.getMethod("sum")
    println(lookup.unreflect(m).invokeWithArguments(Point(3, 4)))
    val sm = Point::class.java.getMethod("origin")
    println(lookup.unreflect(sm).invokeWithArguments())
    val c = Point::class.java.getConstructor(i, i)
    println(lookup.unreflectConstructor(c).invokeWithArguments(8, 9))
    val f = Point::class.java.getDeclaredField("x")
    f.isAccessible = true
    println(lookup.unreflectGetter(f).invokeWithArguments(Point(11, 0)))
    val q = Point(0, 0)
    lookup.unreflectSetter(f).invokeWithArguments(q, 12)
    println(q)

    // Access and missing members.
    attempt("missing method") { lookup.findVirtual(Point::class.java, "nope", MethodType.methodType(i)) }
    attempt("missing static") { lookup.findStatic(Point::class.java, "nope", MethodType.methodType(v, i)) }
    attempt("missing field") { lookup.findGetter(Point::class.java, "z", i) }
    attempt("missing ctor") { lookup.findConstructor(Point::class.java, MethodType.methodType(v)) }
    attempt("private", false) { lookup.findVirtual(Point::class.java, "hidden", MethodType.methodType(str)) }
    attempt("private field", false) { lookup.findGetter(Point::class.java, "secret", str) }
    attempt("own private") {
        Point(0, 0).lookupHere().findVirtual(Point::class.java, "hidden", MethodType.methodType(str)).invokeWithArguments(Point(0, 0))
    }
    attempt("public lookup") { MethodHandles.publicLookup().findVirtual(Point::class.java, "sum", MethodType.methodType(i)).invokeWithArguments(Point(1, 1)) }
    attempt("null receiver", false) { sum.invokeWithArguments(null) }
    attempt("bindTo int") { max.bindTo(1) }
    println(lookup.lookupClass().name)
    println(lookup.`in`(Point::class.java).lookupClass().name)
    println(WrongMethodTypeException("x").message)
}

// kotlinc: -java-parameters
import java.lang.reflect.Executable

// The names and flags that -java-parameters gives methods' parameters,
// read through Java reflection: receivers, setters, enum and inner class
// constructors, delegation, value classes, generated members, lambdas and
// local functions.

interface Api<T> {
    fun over(x: T): T
    var level: Int
    fun body(p: Int) = p
}

class Impl(l: Long) : Api<String> {
    override var level = 1
    override fun over(x: String) = x

    @JvmOverloads
    fun more(a: Int, b: Int = 2, vararg rest: String) = a + b + rest.size
    fun String.ext(k: Int) = length + k
    val String.prop: Int get() = length
    var custom: Int
        get() = 1
        set(written) {}

    inner class In(val i: Int)

    companion object {
        @JvmStatic
        fun create(seed: Int) = Impl(seed.toLong())
    }
}

class Delegating(api: Api<String>) : Api<String> by api

enum class Color(val rgb: Int) {
    RED(1),
    BLUE(2) {
        override fun mix(with: Int) = with
    };

    open fun mix(with: Int) = rgb + with
}

data class Point(val x: Int, val y: Int)

@JvmInline
value class Name(val text: String) {
    fun plus(more: String) = text + more
}

suspend fun later(delay: Int) = delay

fun top(list: List<String>, vararg xs: Int) = list.size + xs.size

fun local(captured: Int): Any {
    class Local(val own: Int) {
        fun sum() = own + captured
    }
    return Local(1)
}

// The methods of lambdas and local functions: captures, this, a
// receiver, destructured and unused parameters.
class Lambdas(val k: Int) {
    fun all(x: Int, s: String): List<Any> {
        val plain = { y: Int -> y + x + k }
        val destructured: (Point) -> Int = { (a, b) -> a + b }
        val unused: (Int, Int) -> Int = { _, z -> z }
        val withReceiver: String.(Int) -> String = { n -> this + n + s }
        fun Int.local(q: Int) = this + q + x
        fun inner(q: Int) = q + x
        return listOf(plain, destructured, unused, withReceiver, 1.local(2), inner(3))
    }

    val inGetter: (Int) -> Int get() = { it + k }
    var inSetter: Int = 0
        set(v) {
            fun Int.twice() = this * 2
            field = v.twice()
        }
}

class Names : AbstractList<String>() {
    override val size get() = 0
    override fun get(index: Int) = ""
}

fun show(cls: Class<*>, lambdas: Boolean = false) {
    println(cls.name)
    val members: List<Executable> = cls.declaredConstructors.toList() + cls.declaredMethods
    members.filter { !it.isSynthetic && it.parameterCount > 0 && it.name != "main" && (lambdas || "lambda" !in it.name) }
        .map { m ->
            val name = if (m.name == cls.name) "<init>" else m.name
            name + m.parameters.map { p ->
                p.type.simpleName + " " + p.name + (if (p.isSynthetic) " synthetic" else "") + if (p.isImplicit) " implicit" else ""
            }
        }
        .sorted().forEach { println("  $it") }
}

fun main() {
    show(Api::class.java)
    show(Class.forName("Api\$DefaultImpls"))
    show(Impl::class.java)
    show(Impl.In::class.java)
    show(Impl.Companion::class.java)
    show(Delegating::class.java)
    show(Color::class.java)
    show(Color.BLUE.javaClass)
    show(Point::class.java)
    show(Name::class.java)
    show(local(1).javaClass)
    show(Names::class.java)
    show(Lambdas::class.java, lambdas = true)
    show(Class.forName("StdlibJavaParametersKt"))
}

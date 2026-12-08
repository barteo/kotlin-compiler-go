// A reference to a var through a projected receiver, Klass<*>::p, is a
// KMutableProperty whose set kotlinc warns may throw: here it doesn't.
class Generic<T>(val tag: String)
class Klass<T> {
    var mutableProperty: Generic<T> = Generic("initial")
    var t: T? = null
}
class Two<A, B> { var b: B? = null }

fun main() {
    val mutableProperty = Klass<*>::mutableProperty
    val k = Klass<Int>()
    mutableProperty.set(k, Generic<String>("set"))
    println(mutableProperty.get(k).tag + " " + mutableProperty.name)

    val out = Klass<out Number>::mutableProperty
    out.set(k, Generic<Double>("out"))
    println(out.get(k).tag)

    val inProjected = Klass<in Int>::mutableProperty
    inProjected.set(k, Generic("in"))
    println(k.mutableProperty.tag)

    val t = Klass<*>::t
    t.set(k, 42)
    println(t.get(k))

    val star: Klass<*> = k
    val bound = star::mutableProperty
    bound.set(Generic<Any>("bound"))
    println(bound.get().tag)

    val b = Two<Int, *>::b
    val two = Two<Int, String>()
    b.set(two, "b")
    println(two.b)
}

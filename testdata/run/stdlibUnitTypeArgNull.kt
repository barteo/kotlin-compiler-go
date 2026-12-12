// A T? or a Java T! that is Unit is Unit?: it takes null and keeps it.
class Box<T>(var t: T?) {
    fun put(x: T?) { t = x }
}

fun <T> id(t: T?): T? = t

fun main() {
    val b = Box<Unit>(null)
    println(b.t)
    b.put(Unit)
    println(b.t)
    b.put(null)
    println(b.t)
    b.t = Unit
    println(b.t)
    b.t = null
    println(b.t)
    println(id<Unit>(null))
    println(id<Unit>(Unit))
    val m = HashMap<String, Unit>()
    m.put("a", Unit)
    println(m.get("a"))
    println(m.get("b"))
    val r = java.util.concurrent.atomic.AtomicReference<Unit>()
    println(r.get())
    r.set(Unit)
    println(r.get())
    r.set(null)
    println(r.get())
}

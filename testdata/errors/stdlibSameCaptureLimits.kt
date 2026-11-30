// A value read from a projected receiver fits that receiver's member only
// where K2 captures both from one stable value: not from another value of
// the same type, nor from a var assigned between, nor through a
// top-level property, whose reads are separate captures.
class Box<T>(var v: T) {
    fun take(): T = v
    fun put(t: T) { v = t }
}

val top: Box<*> = Box(1)

fun f(a: Box<*>, b: Box<*>) {
    a.put(a.take())
    a.put(b.take()) // ERROR inferred type is Any? but Nothing was expected
    top.put(top.take()) // ERROR inferred type is Any? but Nothing was expected
    var c: Box<*> = a
    c.put(c.take())
    c.put(run { c = b; c.take() }) // ERROR inferred type is Any? but Nothing was expected
}

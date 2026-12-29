// A Java collection that an annotation, null-marked code or an
// overridden method makes not null is K2's (Mutable)List<T>, which null
// isn't a value of, though it is both the mutable collection and the
// read-only one.
fun assign(b: B, s: Sub, m: Marked) {
    var l = b.list()
    l = null // ERROR inferred type is Nothing?
    var f = b.field
    f = null // ERROR inferred type is Nothing?
    b.field = null // ERROR inferred type is Nothing?
    b.take(null) // ERROR inferred type is Nothing?
    var n = b.list()
    n = b.nullable() // ERROR type mismatch
    var p = b.list()
    p = b.plain()
    var o = s.list()
    o = null // ERROR inferred type is Nothing?
    s.take(null) // ERROR inferred type is Nothing?
    var k = m.list()
    k = null // ERROR inferred type is Nothing?
    m.field = null // ERROR inferred type is Nothing?
    m.take(null) // ERROR inferred type is Nothing?
    b.take(listOf())
    s.take(mutableListOf())
    m.take(listOf())
    val r: List<String> = s.list()
    val w: MutableList<String> = m.list()
    println(listOf(p, r, w))
}
